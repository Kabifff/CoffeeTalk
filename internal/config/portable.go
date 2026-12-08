// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

package config

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// The portable version keeps its folder choices in portable.txt beside the program, as lines like
//
//	data=data
//	temp=D:\CoffeeTalk temp
//
// A path that doesn't start with a drive letter is inside the program's folder, so the whole
// thing keeps working when a USB stick gets a different drive letter.

// PortableFile is the marker file in a portable copy's folder.
func PortableFile(exeDir string) string {
	if !fileExists(filepath.Join(exeDir, "portable.txt")) {
		for _, name := range []string{"CoffeeTalk.portable", LegacyPortableFile} {
			if p := filepath.Join(exeDir, name); fileExists(p) {
				return p
			}
		}
	}
	return filepath.Join(exeDir, "portable.txt")
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

var portableLine = regexp.MustCompile(`^\s*#?\s*(data|temp)\s*=(.*)$`)

// ReadPortable returns the data and temporary files folders written in a portable copy's
// portable.txt, as full paths, or "" for the ones not set.
func ReadPortable(exeDir string) (data, temp string) {
	f, err := os.Open(PortableFile(exeDir))
	if err != nil {
		return "", ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") {
			continue
		}
		m := portableLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v := strings.Trim(strings.TrimSpace(m[2]), `"`)
		if v == "" {
			continue
		}
		switch m[1] {
		case "data":
			data = resolvePortable(exeDir, v)
		case "temp":
			temp = resolvePortable(exeDir, v)
		}
	}
	return data, temp
}

// WritePortable saves the data and temporary files folders in portable.txt, keeping its other
// lines. temp "" means the temp folder inside the data folder.
func WritePortable(exeDir, data, temp string) error {
	file := PortableFile(exeDir)
	var keep []string
	if b, err := os.ReadFile(file); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
			if portableLine.MatchString(strings.TrimSpace(line)) {
				continue
			}
			keep = append(keep, line)
		}
		for len(keep) > 0 && strings.TrimSpace(keep[len(keep)-1]) == "" {
			keep = keep[:len(keep)-1]
		}
	} else {
		keep = []string{"This file makes CoffeeTalk portable: it keeps everything next to itself instead of in your user profile."}
	}
	if data == "" {
		data = filepath.Join(exeDir, "data")
	}
	keep = append(keep, "", "data="+relPortable(exeDir, data))
	if temp != "" && !SameFolder(temp, StandardTempDir(data)) {
		keep = append(keep, "temp="+relPortable(exeDir, temp))
	} else {
		keep = append(keep, "# temp=  (empty: a \"temp\" folder inside the data folder)")
	}
	nl := "\n"
	if runtime.GOOS == "windows" {
		nl = "\r\n"
	}
	tmp := file + ".new"
	if err := os.WriteFile(tmp, []byte(strings.Join(keep, nl)+nl), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// resolvePortable turns a path from portable.txt into a full path.
func resolvePortable(exeDir, v string) string {
	v = filepath.FromSlash(v)
	if filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	if strings.HasPrefix(v, string(filepath.Separator)) { // \folder on Windows: the program's drive
		return filepath.Clean(filepath.VolumeName(exeDir) + v)
	}
	if filepath.VolumeName(v) != "" { // D:folder isn't a sensible choice; treat it as D:\folder
		return filepath.Clean(filepath.VolumeName(v) + string(filepath.Separator) + v[len(filepath.VolumeName(v)):])
	}
	return filepath.Join(exeDir, v)
}

// relPortable writes a folder inside the program's folder as a relative path.
func relPortable(exeDir, p string) string {
	if SameFolder(p, exeDir) {
		return "."
	}
	if Inside(p, exeDir) {
		if rel, err := filepath.Rel(exeDir, p); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
		prefix := filepath.Clean(exeDir)
		if !strings.HasSuffix(prefix, string(filepath.Separator)) {
			prefix += string(filepath.Separator)
		}
		return filepath.Clean(p)[len(prefix):] // Inside matched ignoring case, so slice rather than filepath.Rel
	}
	return filepath.Clean(p)
}
