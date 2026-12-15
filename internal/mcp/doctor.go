// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package mcp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/download"
)

// The tool troubleshooter works out why a tool server isn't working, step by step, and says what
// to do about it in plain words: is it turned on, can its program be found (or downloaded), does
// its package exist, does its web address answer, is its key accepted, and does it start and
// offer tools.

// Check is one thing the troubleshooter looked at.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, info, warn, fail
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Diagnosis is everything found about one tool server.
type Diagnosis struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Summary string     `json:"summary"`
	Status  string     `json:"status"` // the worst of the checks
	Checks  []Check    `json:"checks"`
	Tools   []ToolInfo `json:"tools,omitempty"`
	Log     string     `json:"log,omitempty"`
}

func (d *Diagnosis) add(status, name, detail, fix string) {
	d.Checks = append(d.Checks, Check{Name: name, Status: status, Detail: detail, Fix: fix})
}

var rank = map[string]int{"ok": 0, "info": 1, "warn": 2, "fail": 3}

func (d *Diagnosis) finish() Diagnosis {
	d.Status = "ok"
	for _, c := range d.Checks {
		if rank[c.Status] > rank[d.Status] {
			d.Status = c.Status
		}
	}
	switch d.Status {
	case "fail":
		for _, c := range d.Checks {
			if c.Status == "fail" {
				d.Summary = c.Detail
				break
			}
		}
	case "warn":
		d.Summary = "It works, but there's something to look at."
	default:
		d.Summary = "Everything looks fine."
	}
	return *d
}

// probe is how the troubleshooter reaches the internet (a variable so tests can stub it).
var probe = &http.Client{Timeout: 12 * time.Second}

// Diagnose checks one saved tool server.
func (m *Manager) Diagnose(ctx context.Context, id string) Diagnosis {
	var c *Config
	for _, x := range m.Configs() {
		if x.ID == id {
			x := x
			c = &x
		}
	}
	if c == nil {
		d := Diagnosis{ID: id, Name: id}
		d.add("fail", "Saved", "There's no tool server with that ID.", "")
		return d.finish()
	}
	return m.DiagnoseConfig(ctx, *c)
}

// DiagnoseConfig checks a tool server's settings (saved or not).
func (m *Manager) DiagnoseConfig(ctx context.Context, c Config) Diagnosis {
	d := Diagnosis{ID: c.ID, Name: c.Name}
	if !c.Enabled && c.ID != "" {
		d.add("warn", "Turned on", "It's turned off, so models can't use its tools.", "Turn it on with the switch on its card.")
	}
	if m.Mobile && c.Transport == "stdio" {
		d.add("fail", "Can run here", "It's a program, and programs can't run as tool servers on a phone.", "Add it on the CoffeeTalk computer instead, or use a tool server with a web address.")
		return d.finish()
	}
	// Placeholders nobody filled in.
	var left []string
	for _, s := range append(append([]string{c.URL, c.Command}, c.Args...), mapValues(c.Env, c.Headers)...) {
		for _, mm := range placeholder.FindAllStringSubmatch(s, -1) {
			if mm[1] != "data" {
				left = append(left, mm[0])
			}
		}
	}
	if len(left) > 0 {
		d.add("fail", "Settings filled in", "Some settings were never filled in: "+strings.Join(left, ", ")+".", "Press Edit and replace them with the real address, key or folder.")
	}
	switch c.Transport {
	case "builtin":
		if IsBuiltin(c.Command) {
			d.add("ok", "Built in", "It's part of CoffeeTalk, so there's nothing to download.", "")
		} else {
			d.add("fail", "Built in", "CoffeeTalk doesn't have a built-in tool called "+c.Command+".", "Remove it and add it again from Add.")
		}
	case "http":
		m.checkAddress(ctx, &d, c)
	default:
		m.checkProgram(ctx, &d, c)
	}
	m.checkRunning(ctx, &d, c)
	if c.ID != "" {
		if !c.Everyone {
			d.add("info", "Who can use it", "Only admins can use its tools.", "If others should too, press Edit and tick “Everyone with an account can use it”.")
		}
		if !c.AutoApprove {
			d.add("info", "Asking first", "CoffeeTalk asks before each use. Voice chats and the watch can't ask, so they skip tools like this one.", "If its tools only read things (search, look-ups), you can tick “Run its tools without asking first” under Edit.")
		}
	}
	return d.finish()
}

func mapValues(ms ...map[string]string) []string {
	var out []string
	for _, m := range ms {
		for _, v := range m {
			out = append(out, v)
		}
	}
	return out
}

// checkProgram looks for a tool server's program, the helpers CoffeeTalk downloads for it and its
// package.
func (m *Manager) checkProgram(ctx context.Context, d *Diagnosis, c Config) {
	if strings.TrimSpace(c.Command) == "" {
		d.add("fail", "Program", "No program is set to start it.", "Press Edit and type the command from the tool's instructions, like “npx -y package-name”.")
		return
	}
	cmd := m.expand(c.Command)
	base := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(cmd), ".cmd"), ".exe"))
	if p, err := exec.LookPath(cmd); err == nil || filepath.IsAbs(cmd) {
		if err != nil {
			d.add("fail", "Program", "The program "+cmd+" isn't there.", "Check the path, or install the program again.")
			return
		}
		d.add("ok", "Program", "Found "+p+".", "")
	} else {
		helper := map[string]string{"npx": "bun", "bunx": "bun", "node": "bun", "bun": "bun", "uvx": "uv", "uv": "uv"}[base]
		switch {
		case helper != "":
			info, rerr := runtimeFor(helper)
			if rerr != nil {
				d.add("fail", "Program", cmd+" isn't installed, and CoffeeTalk has no "+helper+" download for this kind of computer.", "Install Node.js (for npx) or uv (for uvx) yourself.")
				return
			}
			if p := findFile(filepath.Join(m.runtimesDir(), helper), info.bin); p != "" {
				d.add("ok", "Program", cmd+" isn't installed, so CoffeeTalk runs it with its own "+info.name+" ("+p+").", "")
			} else {
				d.add("info", "Program", cmd+" isn't installed. CoffeeTalk downloads "+info.name+" to run it the first time it starts.", "")
				if err := reach(ctx, "https://github.com"); err != nil {
					d.add("fail", "Downloading "+info.name, "CoffeeTalk can't reach GitHub to download "+info.name+": "+err.Error()+".", "Check this computer's internet connection, firewall or proxy, or install "+map[string]string{"bun": "Node.js", "uv": "uv"}[helper]+" yourself.")
				}
			}
		case base == "docker":
			d.add("fail", "Program", "It needs Docker, which isn't installed.", "Install Docker Desktop, start it, then press Restart.")
			return
		case base == "dnx":
			d.add("fail", "Program", "It needs dnx from the .NET 10 SDK, which isn't installed.", "Install the .NET 10 SDK from dot.net, then press Restart.")
			return
		default:
			d.add("fail", "Program", "Couldn't find the program “"+cmd+"” on this computer.", "Install it, or press Edit and give its full path.")
			return
		}
	}
	if base == "docker" {
		ctx2, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx2, cmd, "info", "--format", "{{.ServerVersion}}").CombinedOutput(); err != nil {
			d.add("fail", "Docker running", "Docker is installed but isn't running: "+firstLine(string(out)), "Start Docker Desktop, wait until it says it's running, then press Restart.")
		} else {
			d.add("ok", "Docker running", "Docker "+strings.TrimSpace(string(out))+" is running.", "")
		}
	}
	// Does the package it downloads exist?
	switch base {
	case "npx", "bunx":
		if pkg := packageArg(c.Args); pkg != "" {
			m.checkPackage(ctx, d, "npm", "https://registry.npmjs.org/"+strings.ReplaceAll(npmName(pkg), "/", "%2F"), npmName(pkg))
		}
	case "uvx":
		if pkg := packageArg(c.Args); pkg != "" {
			m.checkPackage(ctx, d, "PyPI", "https://pypi.org/pypi/"+pyName(pkg)+"/json", pyName(pkg))
		}
	}
}

// packageArg is the package a command like "npx -y pkg@1 --flag" or "uvx --from pkg cmd" runs.
func packageArg(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--from" && i+1 < len(args):
			return args[i+1]
		case a == "--python" || a == "-p" || a == "--with" || a == "--package":
			i++ // skip its value
		case strings.HasPrefix(a, "-"):
		default:
			return a
		}
	}
	return ""
}

func npmName(spec string) string {
	if i := strings.LastIndex(spec, "@"); i > 0 {
		return spec[:i]
	}
	return spec
}

func pyName(spec string) string {
	for _, sep := range []string{"==", ">=", "@", "[", "<"} {
		if i := strings.Index(spec, sep); i > 0 {
			spec = spec[:i]
		}
	}
	return spec
}

func (m *Manager) checkPackage(ctx context.Context, d *Diagnosis, where, u, name string) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("User-Agent", download.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := probe.Do(req)
	if err != nil {
		d.add("warn", "Package", "Couldn't reach "+where+" to check the package "+name+": "+err.Error()+".", "If this computer is offline, the tool can only start if it was downloaded before.")
		return
	}
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		d.add("fail", "Package", "There's no package called “"+name+"” on "+where+".", "Check the spelling in its command (press Edit), against the tool's instructions.")
	case resp.StatusCode >= 400:
		d.add("warn", "Package", where+" answered "+resp.Status+" when asked about "+name+".", "")
	default:
		d.add("ok", "Package", name+" is on "+where+".", "")
	}
}

// checkAddress looks up a web tool server, connects and checks that it accepts the key.
func (m *Manager) checkAddress(ctx context.Context, d *Diagnosis, c Config) {
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		d.add("fail", "Address", "“"+c.URL+"” isn't a web address.", "Press Edit and give the full address, starting with https:// (or http:// for one on your own network).")
		return
	}
	host := u.Hostname()
	if net.ParseIP(host) == nil {
		ctx2, cancel := context.WithTimeout(ctx, 8*time.Second)
		_, err := net.DefaultResolver.LookupHost(ctx2, host)
		cancel()
		if err != nil {
			d.add("fail", "Address", "Couldn't find "+host+" on the network.", "Check the spelling. For a server at home, check its name or use its IP address; for one on the internet, check this computer's internet connection.")
			return
		}
	}
	d.add("ok", "Address", host+" was found.", "")
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + ProtocolVersion + `","capabilities":{},"clientInfo":{"name":"CoffeeTalk","version":"troubleshooter"}}}`
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", ProtocolVersion)
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	resp, err := probe.Do(req)
	if err != nil {
		var cert *tls.CertificateVerificationError
		switch {
		case errors.As(err, &cert) || strings.Contains(err.Error(), "certificate"):
			d.add("fail", "Connecting", "The server's security certificate isn't valid: "+err.Error()+".", "For a server on your own network, try http:// instead of https://, or fix its certificate.")
		case strings.Contains(err.Error(), "refused"):
			d.add("fail", "Connecting", "Nothing is answering at "+u.Host+".", "Check the server is running, and the port number is right. A firewall may also be blocking it.")
		case strings.Contains(err.Error(), "Timeout") || strings.Contains(err.Error(), "deadline"):
			d.add("fail", "Connecting", u.Host+" didn't answer in time.", "Check the server is running and reachable from this computer.")
		default:
			d.add("fail", "Connecting", "Couldn't connect: "+err.Error()+".", "Check the address and this computer's internet connection.")
		}
		return
	}
	resp.Body.Close()
	auth := len(c.Headers) > 0 || strings.Contains(strings.ToLower(c.URL), "key=") || strings.Contains(strings.ToLower(c.URL), "token=")
	switch s := resp.StatusCode; {
	case s == 401 || s == 403:
		if auth {
			d.add("fail", "Key or token", "The service didn't accept the key or token ("+resp.Status+").", "Make a new one on the service's site, check it hasn't expired and has the permissions you want, then press Edit and paste it.")
		} else {
			d.add("fail", "Key or token", "The service wants a key or token ("+resp.Status+"), and none is set.", "Get one from the service, then press Edit and add it under Headers, like “Authorization: Bearer …”.")
		}
	case s == 404:
		d.add("fail", "Connecting", "There's nothing at that address ("+resp.Status+").", "Check the path at the end of the address: tool servers usually end in /mcp (or /sse for older ones).")
	case s == 405:
		d.add("warn", "Connecting", "The server didn't take a POST request ("+resp.Status+"). It may be an older kind of tool server; CoffeeTalk tries that too.", "If it still fails, check that the address ends in /sse for older servers.")
	case s >= 500:
		d.add("fail", "Connecting", "The service has a problem of its own ("+resp.Status+").", "Try again later; if it keeps happening, tell whoever runs the service.")
	case s >= 400:
		d.add("warn", "Connecting", "The service answered "+resp.Status+".", "")
	default:
		d.add("ok", "Connecting", "The server answered ("+resp.Status+").", "")
	}
}

// checkRunning reports how the server is doing, and for one that isn't running, tries starting
// a fresh copy to see what goes wrong.
func (m *Manager) checkRunning(ctx context.Context, d *Diagnosis, c Config) {
	if c.ID != "" {
		for _, st := range m.Statuses() {
			if st.ID != c.ID {
				continue
			}
			if st.State == "ready" {
				d.Tools = st.Tools
				if len(st.Tools) == 0 {
					d.add("warn", "Tools", "It's running ("+st.Server+") but offers no tools.", "Some servers only offer tools once they're set up; check its instructions.")
				} else {
					d.add("ok", "Tools", fmt.Sprintf("It's running (%s) and offers %d tools: %s.", st.Server, len(st.Tools), toolNames(st.Tools)), "")
				}
				return
			}
			if st.State == "starting" {
				d.add("info", "Starting", "It's starting right now. "+st.Error, "The first start downloads the tool, which can take a few minutes on a slow connection.")
			}
		}
	}
	if !c.Enabled && c.ID != "" {
		return
	}
	// Start a separate copy, so its messages can be read.
	ctx2, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cl, err := m.connect(ctx2, c)
	if cl != nil {
		d.Log = cl.logText()
	}
	if err != nil {
		detail, fix := explain(err.Error(), d.Log)
		d.add("fail", "Starting", detail, fix)
		return
	}
	defer cl.close()
	tools := cl.toolList()
	for _, t := range tools {
		d.Tools = append(d.Tools, ToolInfo{Name: t.Name, Description: firstLine(t.Description)})
	}
	if len(tools) == 0 {
		d.add("warn", "Tools", "It started ("+cl.info+") but offers no tools.", "Some servers only offer tools once they're set up; check its instructions.")
	} else {
		d.add("ok", "Tools", fmt.Sprintf("A test start worked (%s): %d tools: %s.", cl.info, len(tools), toolNames(d.Tools)), "If it still shows a problem on its card, press Restart.")
	}
}

func toolNames(list []ToolInfo) string {
	var n []string
	for i, t := range list {
		if i == 8 {
			n = append(n, fmt.Sprintf("and %d more", len(list)-8))
			break
		}
		n = append(n, t.Name)
	}
	return strings.Join(n, ", ")
}

func reach(ctx context.Context, u string) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	req.Header.Set("User-Agent", download.UserAgent)
	resp, err := probe.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

var envMissing = regexp.MustCompile(`\b([A-Z][A-Z0-9_]{3,})\b[^\n]{0,40}?\b(is not set|not set|is missing|missing|is required|required|must be set|not found|undefined)`)

// explain turns a start error and the server's own messages into a plain description and a fix.
func explain(errText, logText string) (string, string) {
	all := strings.ToLower(errText + "\n" + logText)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(all, strings.ToLower(w)) {
				return true
			}
		}
		return false
	}
	detail := "It didn't start: " + errText + "."
	switch {
	case has("npm err! 404", "e404", "404 not found - get https://registry.npmjs.org", "package not found"):
		return detail, "The package name in its command isn't on npm. Check the spelling against the tool's instructions (press Edit)."
	case has("no solution found when resolving", "was not found in the package registry", "no matching distribution"):
		return detail, "uv couldn't find that Python package (or that version). Check the spelling in its command, or remove a version number after @."
	case has("requires-python", "requires a different python", "python version"):
		return detail, "It needs another version of Python. uv can fetch it: press Edit and add “--python 3.12” right after uvx, then Save."
	case has("modulenotfounderror", "cannot find module", "err_module_not_found"):
		return detail, "The tool's own files are incomplete. Press Restart; if it keeps happening, the tool's maker needs to fix it, or an older version may work."
	case has("eaddrinuse", "address already in use", "only one usage of each socket address"):
		return detail, "Another program is already using the network port it wants. Close the other copy of the tool (or the program using that port), then press Restart."
	case has("unauthorized", "invalid api key", "invalid_api_key", "api key is invalid", "authentication failed", "401", "403 forbidden", "bad credentials"):
		return detail, "The key or token isn't accepted. Make a new one, then press Edit and paste it."
	}
	if m := envMissing.FindStringSubmatch(errText + "\n" + logText); m != nil && !strings.HasPrefix(m[1], "HTTP") {
		return detail, "It needs the setting " + m[1] + ". Press Edit and add a line “" + m[1] + "=…” under Environment variables, with the value from the tool's instructions."
	}
	switch {
	case has("econnrefused", "connection refused"):
		return detail, "Something it connects to isn't running (a database, app or device). Start that first, then press Restart."
	case has("certificate", "x509", "self signed", "self-signed"):
		return detail, "A security certificate wasn't accepted. A proxy or antivirus that checks web traffic can cause this; try turning that off for this tool."
	case has("eacces", "permission denied", "access is denied", "operation not permitted"):
		return detail, "It wasn't allowed to open a file or folder. Check the folder or file in its settings, and that your Windows account may use it."
	case has("enoent", "is not recognized as an internal or external command", "command not found", "no such file or directory", "couldn't find the program"):
		return detail, "A program or file it needs wasn't found. Check the command and any folder or file paths under Edit."
	case has("timeout", "timed out", "deadline exceeded"):
		return detail, "It took too long. The first start downloads the tool; on a slow connection that can take a few minutes. Press Restart and wait, or run the Troubleshooter again."
	case has("docker", "daemon"):
		return detail, "Docker isn't running. Start Docker Desktop, then press Restart."
	case has("serial", "com port", "/dev/tty"):
		return detail, "It couldn't open the device's port. Check the device is plugged in and no other program (another copy of the tool, a web flasher or serial monitor) is using it."
	case logText != "":
		return detail, "Read the messages below from the tool itself for what it needs, then press Edit to fix its settings."
	}
	return detail, "Check its settings under Edit against the tool's instructions, then press Restart."
}
