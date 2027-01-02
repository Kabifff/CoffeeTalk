// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Kabifff and the CoffeeTalk contributors

// Package server is CoffeeTalk's web server: the app's own API, the interface, and
// OpenAI-, Anthropic- and Ollama-compatible endpoints for other programs.
package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Kabifff/CoffeeTalk/internal/auth"
	"github.com/Kabifff/CoffeeTalk/internal/cloud"
	"github.com/Kabifff/CoffeeTalk/internal/config"
	"github.com/Kabifff/CoffeeTalk/internal/engine"
	"github.com/Kabifff/CoffeeTalk/internal/mcp"
	"github.com/Kabifff/CoffeeTalk/internal/models"
	"github.com/Kabifff/CoffeeTalk/internal/pictures"
	"github.com/Kabifff/CoffeeTalk/internal/remote"
	"github.com/Kabifff/CoffeeTalk/internal/report"
	"github.com/Kabifff/CoffeeTalk/internal/storage"
	"github.com/Kabifff/CoffeeTalk/internal/store"
	"github.com/Kabifff/CoffeeTalk/internal/update"
	"github.com/Kabifff/CoffeeTalk/internal/voice"
)

// Server holds everything the handlers need.
type Server struct {
	Opts   config.Options
	St     *store.Store
	Eng    *engine.Manager
	Models *models.Manager
	Remote *remote.Manager
	Voice  *voice.Manager
	Speech *voice.Speech // natural voices
	Pics   *pictures.Manager
	// OtherApps is dictating and rewriting in other Windows programs; nil where that can't be.
	OtherApps OtherApps
	MCP       *mcp.Manager
	Update    *update.Manager
	Reports   *report.Manager
	Cloud     *cloud.Client
	// Restart quits CoffeeTalk and starts it again (after the data folder moves).
	Restart func()
	// RestartFrom quits and starts the CoffeeTalk program at exe (after the portable program moves).
	RestartFrom func(exe string)
	limiter     *auth.Limiter
	tickets     loginTickets // sign-ins waiting for a two-step code
	mover       storage.Mover
	started     int64 // when this run began, so pages can tell CoffeeTalk has restarted
	hub         syncHub
	links       linkCodes
	jobs        replyJobs
	asks        askResults
	recordings  recordings          // being turned into text
	translating sync.Mutex          // held while a translation is being started
	cloudMu     sync.Mutex          // guards per-user cloud settings, monthly budget updates, and retention pruning
	lastPruned  map[int64]time.Time // per-user last auto-retention sweep time
	study       studyJobs           // flashcards being written
	kbs         knowledgeCache
	learn       learner         // things to remember about people (memory.go)
	downloads   downloadTickets // backups about to be downloaded
	tasks       taskRunner      // scheduled tasks (see api_tasks.go)
	audio       audioMaker      // documents read aloud (see api_audio.go)

	replying atomic.Int32 // replies being written right now
	lastChat atomic.Int64 // when someone last sent a message (Unix time)
	backups  atomic.Int32 // backups being made or brought back right now

	approve    approvals  // tool calls waiting for someone's OK
	approvalMu sync.Mutex // guards "always allow" lists
	mux        *http.ServeMux
	static     fs.FS
}

type ctxKey int

const (
	userKey ctxKey = iota
	sessKey
)

const sessionCookie = "kp_session"
const sessionTTL = store.SessionDays * 24 * time.Hour

// New builds the server. static is the web interface files.
func New(opts config.Options, st *store.Store, eng *engine.Manager, mods *models.Manager, static fs.FS) *Server {
	s := &Server{Opts: opts, St: st, Eng: eng, Models: mods, static: static,
		limiter: auth.NewLimiter(8, 15*time.Minute), mux: http.NewServeMux(), started: time.Now().UnixNano(), learn: learner{delay: learnDelay}}
	s.tasks.stop = make(chan struct{})
	s.audio.stop, s.audio.wake = make(chan struct{}), make(chan struct{}, 1)
	s.routes()
	return s
}

// Handler is the full app with security headers and sign-in applied.
func (s *Server) Handler() http.Handler { return s.recoverPanics(s.secure(s.identify(s.mux))) }

func (s *Server) routes() {
	m := s.mux
	// Accounts
	m.HandleFunc("GET /api/status", s.handleStatus)
	m.HandleFunc("POST /api/setup", s.handleSetup)
	m.HandleFunc("POST /api/login", s.handleLogin)
	m.HandleFunc("POST /api/login/code", s.handleLoginCode)
	m.HandleFunc("POST /api/signup", s.handleSignup)
	m.HandleFunc("POST /api/logout", s.handleLogout)
	m.HandleFunc("GET /api/me", s.user(s.handleMe))
	m.HandleFunc("GET /api/events", s.user(s.handleEvents))
	m.HandleFunc("POST /api/me/link", s.user(s.handleNewLink))
	m.HandleFunc("POST /api/link", s.handleRedeemLink)
	m.HandleFunc("GET /api/voice/ask/{id}", s.user(s.handleAskResult))
	m.HandleFunc("GET /api/link/info", s.user(s.handleLinkInfo))
	m.HandleFunc("PUT /api/me", s.user(s.handleUpdateMe))
	m.HandleFunc("POST /api/me/password", s.user(s.handleChangePassword))
	m.HandleFunc("GET /api/me/sessions", s.user(s.handleSessions))
	m.HandleFunc("GET /api/me/two-step", s.user(s.handleTwoStepStatus))
	m.HandleFunc("POST /api/me/two-step/start", s.user(s.handleTwoStepStart))
	m.HandleFunc("POST /api/me/two-step/confirm", s.user(s.handleTwoStepConfirm))
	m.HandleFunc("POST /api/me/two-step/off", s.user(s.handleTwoStepOff))
	m.HandleFunc("POST /api/me/two-step/recovery", s.user(s.handleNewRecoveryCodes))
	m.HandleFunc("GET /api/me/sign-ins", s.user(s.handleMySignIns))
	m.HandleFunc("DELETE /api/me/sessions/{id}", s.user(s.handleDeleteSession))
	m.HandleFunc("GET /api/me/keys", s.user(s.handleKeys))
	m.HandleFunc("POST /api/me/keys", s.user(s.handleCreateKey))
	m.HandleFunc("DELETE /api/me/keys/{id}", s.user(s.handleDeleteKey))
	m.HandleFunc("PATCH /api/me/keys/{id}", s.user(s.handleUpdateKey))
	m.HandleFunc("GET /api/people", s.user(s.handlePeople))
	m.HandleFunc("GET /api/me/history-sharing", s.user(s.handleHistorySharing))
	m.HandleFunc("PUT /api/me/history-sharing", s.user(s.handleSetHistorySharing))
	m.HandleFunc("GET /api/me/cards", s.user(s.handleCards))
	m.HandleFunc("PUT /api/me/cards", s.user(s.handleSaveCards))
	m.HandleFunc("DELETE /api/me/cards", s.user(s.handleResetCards))
	// Chats
	m.HandleFunc("GET /api/chats", s.user(s.handleListChats))
	m.HandleFunc("GET /api/chats/export", s.user(s.handleExportAll))
	m.HandleFunc("POST /api/chats", s.user(s.handleCreateChat))
	m.HandleFunc("GET /api/chats/{id}", s.user(s.handleGetChat))
	m.HandleFunc("PATCH /api/chats/{id}", s.user(s.handleUpdateChat))
	m.HandleFunc("DELETE /api/chats/{id}", s.user(s.handleDeleteChat))
	m.HandleFunc("GET /api/projects", s.user(s.handleListProjects))
	m.HandleFunc("POST /api/projects", s.user(s.handleSaveProject))
	m.HandleFunc("GET /api/projects/{id}", s.user(s.handleGetProject))
	m.HandleFunc("PUT /api/projects/{id}", s.user(s.handleSaveProject))
	m.HandleFunc("DELETE /api/projects/{id}", s.user(s.handleDeleteProject))
	m.HandleFunc("POST /api/chats/{id}/messages", s.user(s.handleSend))
	m.HandleFunc("POST /api/chats/{id}/truncate", s.user(s.handleTruncate))
	m.HandleFunc("POST /api/chats/{id}/branch", s.user(s.handleBranch))
	m.HandleFunc("POST /api/chats/{id}/stop", s.user(s.handleStopReply))
	m.HandleFunc("GET /api/chats/{id}/shares", s.user(s.handleGetShares))
	m.HandleFunc("PUT /api/chats/{id}/shares", s.user(s.handleSetShares))
	m.HandleFunc("GET /api/chats/{id}/export", s.user(s.handleExport))
	m.HandleFunc("GET /api/chats/{id}/pictures/{msg}/{n}", s.user(s.handleSavePicture))
	m.HandleFunc("POST /api/chats/{id}/translate", s.user(s.handleTranslate))
	m.HandleFunc("GET /api/chats/{id}/files/{file}", s.user(s.handleFile))
	m.HandleFunc("GET /api/search", s.user(s.handleSearch))
	// What's remembered about the person asking
	m.HandleFunc("GET /api/memory", s.user(s.handleMemory))
	m.HandleFunc("PUT /api/memory", s.user(s.handleMemoryOn))
	m.HandleFunc("POST /api/memory", s.user(s.handleSaveMemory))
	m.HandleFunc("DELETE /api/memory", s.user(s.handleDeleteMemory))
	m.HandleFunc("PUT /api/memory/{id}", s.user(s.handleSaveMemory))
	m.HandleFunc("DELETE /api/memory/{id}", s.user(s.handleDeleteMemory))
	// Backups and importing
	m.HandleFunc("GET /api/backup", s.user(s.handleBackups))
	m.HandleFunc("POST /api/backup", s.user(s.handleMakeBackup))
	m.HandleFunc("GET /api/backup/download/{id}", s.user(s.handleDownloadBackup))
	m.HandleFunc("POST /api/backup/files/{name}/restore", s.user(s.handleRestoreBackup))
	m.HandleFunc("DELETE /api/backup/files/{name}", s.user(s.handleDeleteBackup))
	m.HandleFunc("POST /api/import", s.user(s.handleImport))
	// Scheduled tasks
	m.HandleFunc("GET /api/tasks", s.tasksOn(s.handleListTasks))
	m.HandleFunc("POST /api/tasks", s.tasksOn(s.handleSaveTask))
	m.HandleFunc("PATCH /api/tasks/{id}", s.tasksOn(s.handleSaveTask))
	m.HandleFunc("DELETE /api/tasks/{id}", s.tasksOn(s.handleDeleteTask))
	m.HandleFunc("POST /api/tasks/{id}/run", s.tasksOn(s.handleRunTask))
	// Assistants
	m.HandleFunc("GET /api/assistants", s.user(s.handleListAssistants))
	m.HandleFunc("POST /api/assistants", s.user(s.handleSaveAssistant))
	m.HandleFunc("PUT /api/assistants/{id}", s.user(s.handleSaveAssistant))
	m.HandleFunc("DELETE /api/assistants/{id}", s.user(s.handleDeleteAssistant))
	m.HandleFunc("GET /api/knowledge", s.user(s.handleListKnowledge))
	m.HandleFunc("POST /api/knowledge", s.user(s.handleSaveKnowledge))
	m.HandleFunc("GET /api/knowledge/{id}", s.user(s.handleGetKnowledge))
	m.HandleFunc("PUT /api/knowledge/{id}", s.user(s.handleSaveKnowledge))
	m.HandleFunc("DELETE /api/knowledge/{id}", s.user(s.handleDeleteKnowledge))
	m.HandleFunc("POST /api/knowledge/{id}/docs", s.user(s.handleAddKnowledgeDoc))
	m.HandleFunc("DELETE /api/knowledge/{id}/docs/{doc}", s.user(s.handleDeleteKnowledgeDoc))
	m.HandleFunc("POST /api/knowledge/{id}/embed", s.user(s.handleEmbedKnowledge))
	m.HandleFunc("GET /api/knowledge/{id}/search", s.user(s.handleSearchKnowledge))
	// Flashcards and quizzes
	m.HandleFunc("GET /api/study", s.user(s.handleDecks))
	m.HandleFunc("POST /api/study", s.user(s.handleNewDeck))
	m.HandleFunc("GET /api/study/{id}", s.user(s.handleDeck))
	m.HandleFunc("PATCH /api/study/{id}", s.user(s.handleRenameDeck))
	m.HandleFunc("DELETE /api/study/{id}", s.user(s.handleDeleteDeck))
	m.HandleFunc("POST /api/study/{id}/more", s.user(s.handleMoreCards))
	m.HandleFunc("POST /api/study/{id}/stop", s.user(s.handleStopCards))
	m.HandleFunc("POST /api/study/{id}/cards", s.user(s.handleSaveStudyCard))
	m.HandleFunc("PUT /api/study/{id}/cards/{card}", s.user(s.handleSaveStudyCard))
	m.HandleFunc("DELETE /api/study/{id}/cards/{card}", s.user(s.handleDeleteStudyCard))
	m.HandleFunc("POST /api/study/{id}/cards/{card}/answer", s.user(s.handleStudyAnswer))
	// Models (everyone can see and use; admins install and remove)
	m.HandleFunc("GET /api/models", s.user(s.handleListModels))
	m.HandleFunc("GET /api/catalog", s.user(s.handleCatalog))
	m.HandleFunc("POST /api/models/download", s.admin(s.handleDownload))
	m.HandleFunc("GET /api/downloads", s.user(s.handleDownloads))
	m.HandleFunc("DELETE /api/downloads/{id}", s.admin(s.handleCancelDownload))
	m.HandleFunc("PATCH /api/models/{id}", s.admin(s.handleUpdateModel))
	m.HandleFunc("DELETE /api/models/{id}", s.admin(s.handleDeleteModel))
	m.HandleFunc("GET /api/models/{id}/fit", s.user(s.handleModelFit))
	m.HandleFunc("POST /api/models/{id}/load", s.user(s.handleLoadModel))
	m.HandleFunc("POST /api/models/{id}/unload", s.admin(s.handleUnloadModel))
	m.HandleFunc("GET /api/models/{id}/logs", s.admin(s.handleModelLogs))
	m.HandleFunc("GET /api/models/{id}/info", s.user(s.handleModelInfo))
	m.HandleFunc("POST /api/models/{id}/copy", s.admin(s.handleCopyModel))
	m.HandleFunc("POST /api/models/import-ollama", s.admin(s.handleImportOllama))
	m.HandleFunc("POST /api/models/import-file", s.admin(s.handleImportFile))
	m.HandleFunc("GET /api/hub/search", s.user(s.handleHubSearch))
	m.HandleFunc("GET /api/hub/files", s.user(s.handleHubFiles))
	m.HandleFunc("GET /api/hub/readme", s.user(s.handleHubReadme))
	// Engine, settings, accounts, remote access (admins)
	m.HandleFunc("GET /api/engine", s.user(s.handleEngine))
	m.HandleFunc("POST /api/engine/install", s.admin(s.handleEngineInstall))
	m.HandleFunc("PUT /api/engine/limits", s.admin(s.handleEngineLimits))
	m.HandleFunc("GET /api/admin/settings", s.admin(s.handleGetSettings))
	m.HandleFunc("PUT /api/admin/settings", s.admin(s.handlePutSettings))
	m.HandleFunc("PUT /api/admin/start-at-login", s.admin(s.handleStartAtLogin))
	m.HandleFunc("GET /api/admin/users", s.admin(s.handleListUsers))
	m.HandleFunc("GET /api/admin/sign-ins", s.admin(s.handleSignIns))
	m.HandleFunc("POST /api/admin/users", s.admin(s.handleCreateUser))
	m.HandleFunc("PATCH /api/admin/users/{id}", s.admin(s.handleUpdateUser))
	m.HandleFunc("DELETE /api/admin/users/{id}", s.admin(s.handleDeleteUser))
	m.HandleFunc("GET /api/remote", s.admin(s.handleRemoteStatus))
	m.HandleFunc("PUT /api/remote", s.admin(s.handleRemoteSave))
	m.HandleFunc("POST /api/remote/tailscale/logout", s.admin(s.handleTailscaleLogout))
	// Voice (speech-to-text runs on this machine with Whisper)
	m.HandleFunc("GET /api/voice", s.user(s.handleVoiceStatus))
	m.HandleFunc("PUT /api/voice", s.admin(s.voiceOn(s.handleVoiceSettings)))
	m.HandleFunc("POST /api/voice/engine", s.admin(s.voiceOn(s.handleVoiceEngine)))
	m.HandleFunc("POST /api/voice/transcribe", s.apiUser(s.voiceOn(s.handleTranscribe)))
	m.HandleFunc("POST /api/chats/{id}/recording", s.user(s.voiceOn(s.handleNewRecording)))
	m.HandleFunc("PUT /api/recordings/{id}/{piece}", s.user(s.handleRecordingPiece))
	m.HandleFunc("POST /api/recordings/{id}/end", s.user(s.handleRecordingEnd))
	m.HandleFunc("POST /api/voice/ask", s.apiUser(s.handleVoiceAsk)) // typed questions work without voice
	m.HandleFunc("GET /api/voice/speech", s.apiUser(s.handleSpeechStatus))
	m.HandleFunc("PUT /api/voice/speech", s.admin(s.handleSpeechSettings))
	m.HandleFunc("POST /api/voice/speak", s.apiUser(s.handleSpeak))
	// Optional cloud providers (BYOK), Private Mode, usage limits, Roundtable & Debates
	m.HandleFunc("GET /api/cloud", s.user(s.handleGetCloud))
	m.HandleFunc("PUT /api/cloud", s.user(s.handlePutCloud))
	m.HandleFunc("POST /api/cloud/{provider}/test", s.user(s.handleTestCloud))
	m.HandleFunc("POST /api/cloud/usage/reset", s.user(s.handleResetCloudUsage))
	m.HandleFunc("POST /api/cloud/route", s.user(s.handleRouteQuestion))
	m.HandleFunc("GET /api/roundtable/participants", s.user(s.handleRoundtableParticipants))
	m.HandleFunc("POST /api/roundtable", s.user(s.handleRoundtable))
	m.HandleFunc("POST /api/roundtable/compare", s.user(s.handleRoundtableCompare))
	m.HandleFunc("POST /api/debate", s.user(s.handleDebate))
	// Documents to listen to
	m.HandleFunc("GET /api/audio", s.audioOn(s.handleListAudio))
	m.HandleFunc("POST /api/audio", s.audioOn(s.handleNewAudio))
	m.HandleFunc("GET /api/audio/{id}", s.audioOn(s.handleGetAudio))
	m.HandleFunc("PATCH /api/audio/{id}", s.audioOn(s.handleUpdateAudio))
	m.HandleFunc("DELETE /api/audio/{id}", s.audioOn(s.handleDeleteAudio))
	m.HandleFunc("GET /api/audio/{id}/parts/{n}", s.audioOn(s.handleAudioPart))
	m.HandleFunc("GET /api/audio/{id}/file", s.audioOn(s.handleSaveAudio))
	// Dictating and rewriting in other Windows programs
	m.HandleFunc("GET /api/anywhere", s.admin(s.handleAnywhere))
	m.HandleFunc("PUT /api/anywhere", s.admin(s.handleAnywhere))
	// Making pictures: admins download what it needs, people use it in chats
	m.HandleFunc("GET /api/pictures", s.user(s.handlePictures))
	m.HandleFunc("POST /api/pictures/download", s.admin(s.picturesOn(s.handleGetPictures)))
	m.HandleFunc("DELETE /api/pictures/download", s.admin(s.picturesOn(s.handleStopGettingPictures)))
	m.HandleFunc("DELETE /api/pictures", s.admin(s.picturesOn(s.handleRemovePictures)))
	// Tools (MCP servers): admins set them up, people use them in chats
	m.HandleFunc("GET /api/mcp", s.admin(s.mcpOn(s.handleMCP)))
	m.HandleFunc("PUT /api/mcp", s.admin(s.mcpOn(s.handleSaveMCP)))
	m.HandleFunc("POST /api/mcp/{id}/restart", s.admin(s.mcpOn(s.handleRestartMCP)))
	m.HandleFunc("POST /api/mcp/{id}/diagnose", s.admin(s.mcpOn(s.handleDiagnoseMCP)))
	m.HandleFunc("POST /api/mcp/diagnose", s.admin(s.mcpOn(s.handleDiagnoseAllMCP)))
	m.HandleFunc("GET /api/mcp/registry", s.admin(s.mcpOn(s.handleMCPRegistry)))
	m.HandleFunc("GET /api/tools", s.user(s.handleMyTools))
	m.HandleFunc("DELETE /api/tools/approvals", s.user(s.handleForgetToolApprovals))
	m.HandleFunc("POST /api/chats/{id}/tools/{call}", s.user(s.handleToolDecision))
	// Updates (from GitHub Releases)
	m.HandleFunc("GET /api/update", s.user(s.handleUpdateStatus))
	m.HandleFunc("PUT /api/update", s.admin(s.handleUpdateMode))
	m.HandleFunc("POST /api/update/check", s.admin(s.handleUpdateCheck))
	m.HandleFunc("POST /api/update/download", s.admin(s.handleUpdateDownload))
	m.HandleFunc("POST /api/update/install", s.admin(s.handleUpdateInstall))
	// Crash and bug reports (sent only when someone says so)
	m.HandleFunc("GET /api/reports", s.admin(s.reportsOn(s.handleReports)))
	m.HandleFunc("PUT /api/reports/mode", s.admin(s.reportsOn(s.handleReportMode)))
	m.HandleFunc("GET /api/reports/{id}", s.admin(s.reportsOn(s.handleReport)))
	m.HandleFunc("POST /api/reports/{id}/send", s.admin(s.reportsOn(s.handleSendReport)))
	m.HandleFunc("DELETE /api/reports/{id}", s.admin(s.reportsOn(s.handleDiscardReport)))
	m.HandleFunc("POST /api/reports/page-error", s.user(s.reportsOn(s.handlePageCrash)))
	m.HandleFunc("POST /api/reports/bug", s.user(s.reportsOn(s.handleBugReport)))
	// Where the data folder is, and moving it
	m.HandleFunc("GET /api/storage", s.adminOrFirstRun(s.handleStorage))
	m.HandleFunc("POST /api/storage/paths", s.adminOrFirstRun(s.handleSetPaths))
	m.HandleFunc("POST /api/storage/move", s.admin(s.handleMoveData))
	m.HandleFunc("DELETE /api/storage/old", s.admin(s.handleDeleteOldData))
	m.HandleFunc("DELETE /api/storage/temp", s.admin(s.handleClearTemp))
	// Compatible APIs for other programs
	m.HandleFunc("GET /v1/models", s.apiUser(s.handleOAIModels))
	m.HandleFunc("POST /v1/chat/completions", s.apiUser(s.proxyByModel("/v1/chat/completions", false)))
	m.HandleFunc("POST /v1/completions", s.apiUser(s.proxyByModel("/v1/completions", false)))
	m.HandleFunc("POST /v1/embeddings", s.apiUser(s.proxyByModel("/v1/embeddings", false)))
	m.HandleFunc("POST /v1/responses", s.apiUser(s.proxyByModel("/v1/responses", true)))
	m.HandleFunc("POST /v1/messages", s.apiUser(s.proxyByModel("/v1/messages", true)))
	m.HandleFunc("POST /v1/messages/count_tokens", s.apiUser(s.proxyByModel("/v1/messages/count_tokens", true)))
	m.HandleFunc("GET /api/v0/models", s.apiUser(s.handleLMModels))
	m.HandleFunc("GET /api/v0/models/{model...}", s.apiUser(s.handleLMModel))
	m.HandleFunc("POST /api/v0/chat/completions", s.apiUser(s.proxyByModel("/v1/chat/completions", false)))
	m.HandleFunc("POST /api/v0/completions", s.apiUser(s.proxyByModel("/v1/completions", false)))
	m.HandleFunc("POST /api/v0/embeddings", s.apiUser(s.proxyByModel("/v1/embeddings", false)))
	m.HandleFunc("GET /api/version", s.ollamaGate(s.handleOllamaVersion))
	m.HandleFunc("GET /api/tags", s.ollamaGate(s.handleOllamaTags))
	m.HandleFunc("GET /api/ps", s.ollamaGate(s.handleOllamaPs))
	m.HandleFunc("POST /api/show", s.ollamaGate(s.handleOllamaShow))
	m.HandleFunc("POST /api/chat", s.ollamaGate(s.handleOllamaChat))
	m.HandleFunc("POST /api/generate", s.ollamaGate(s.handleOllamaGenerate))
	m.HandleFunc("POST /api/embed", s.ollamaGate(s.handleOllamaEmbed(false)))
	m.HandleFunc("POST /api/embeddings", s.ollamaGate(s.handleOllamaEmbed(true)))
	m.HandleFunc("POST /api/pull", s.ollamaGate(s.ollamaAdmin(s.handleOllamaPull)))
	m.HandleFunc("DELETE /api/delete", s.ollamaGate(s.ollamaAdmin(s.handleOllamaDelete)))
	m.HandleFunc("POST /api/copy", s.ollamaGate(s.ollamaAdmin(s.handleOllamaCopy)))
	// The interface
	m.HandleFunc("GET /", s.handleStatic)
}

// --- middleware ---

func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(self)")
		if !strings.HasPrefix(r.URL.Path, "/v1/") {
			h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		}
		limit := int64(64 << 20)
		if r.URL.Path == "/api/import" {
			limit = maxImport // goes to a file, not into memory
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		if s.cors(w, r) {
			return // a browser asking first; answered
		}
		next.ServeHTTP(w, r)
	})
}

// cors lets web pages on other sites use the model APIs (OpenAI-, LM Studio- and Ollama-style)
// when an admin allows it, like LM Studio's "Enable CORS" and Ollama's OLLAMA_ORIGINS. Only those
// APIs: CoffeeTalk's own (accounts, chats, settings) never answer other sites, which is what keeps
// them safe from other websites (see fromCoffeeTalk). Sign-in cookies aren't shared either. It
// reports true when it has answered a browser's preflight request.
func (s *Server) cors(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || !isModelAPI(r.URL.Path) || s.St == nil {
		return false
	}
	allowed := strings.TrimSpace(s.St.GetSetting("api.cors", ""))
	ok := allowed == "*"
	for _, o := range strings.FieldsFunc(allowed, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		if strings.EqualFold(strings.TrimSuffix(o, "/"), origin) {
			ok = true
		}
	}
	if !ok {
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", origin)
	h.Add("Vary", "Origin")
	if r.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Api-Key, Anthropic-Version, OpenAI-Organization")
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

// fromCoffeeTalk reports whether a request that changes something came from CoffeeTalk's own page
// (or another app on purpose), not from a form on some other website that the browser would send
// to this computer without asking: browsers only add a custom header like this after asking
// CoffeeTalk, which never says yes to other sites. Reading (GET) is always fine.
func fromCoffeeTalk(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead || r.Header.Get("X-Kaffeprat") == "1"
}

// IsLocal reports whether a request came from this same computer (not through a tunnel).
func IsLocal(r *http.Request) bool {
	if r.Header.Get("Cf-Connecting-Ip") != "" || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Cf-Ray") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// clientIP is the address a request came from. Behind a Cloudflare Tunnel every request reaches
// CoffeeTalk from this computer (cloudflared runs here), carrying the real address in
// Cf-Connecting-Ip. That header is only believed then: from anywhere else it could be made up to
// get around the limit on wrong passwords.
func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if v := strings.TrimSpace(r.Header.Get("Cf-Connecting-Ip")); v != "" {
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return v
		}
	}
	return host
}

func isSecure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" || r.Header.Get("Cf-Visitor") != ""
}

// identify works out who is asking, from the session cookie or a bearer token / API key.
func (s *Server) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var u *store.User
		var sess string
		viaCookie := false
		if tok := bearer(r); tok != "" {
			h := auth.HashToken(tok)
			if strings.HasPrefix(tok, "kps_") {
				u, _ = s.St.SessionUser(h)
				sess = h
				if u != nil && !u.Disabled {
					s.St.UnlockWithSession(u.ID, h, tok)
				}
			} else if k, err := s.St.APIKeyByHash(h); err == nil {
				u, _ = s.St.UserByID(k.UserID)
				if u != nil && !u.Disabled {
					if msg := keyRefusal(k.Scope, r); msg != "" {
						writeErr(w, http.StatusForbidden, msg)
						return
					}
					s.St.TouchAPIKey(k.ID, clientIP(r), r.UserAgent())
					s.St.UnlockWithAPIKey(u.ID, h, tok)
				}
			}
		} else if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			h := auth.HashToken(c.Value)
			u, _ = s.St.SessionUser(h)
			sess = h
			viaCookie = true
			if u != nil && !u.Disabled {
				s.St.UnlockWithSession(u.ID, h, c.Value)
			}
		}
		if u != nil && u.Disabled {
			u = nil
		}
		// Cookie sign-ins must send our custom header on changes, which other websites can't do (CSRF guard).
		if viaCookie && u != nil && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Kaffeprat") != "1" {
			writeErr(w, http.StatusForbidden, "missing request header")
			return
		}
		ctx := context.WithValue(r.Context(), userKey, u)
		ctx = context.WithValue(ctx, sessKey, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearer(r *http.Request) string {
	if a := r.Header.Get("Authorization"); len(a) > 7 && strings.EqualFold(a[:7], "bearer ") {
		return strings.TrimSpace(a[7:])
	}
	if k := r.Header.Get("X-Api-Key"); k != "" {
		return strings.TrimSpace(k)
	}
	return ""
}

func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userKey).(*store.User)
	return u
}

func currentSession(r *http.Request) string {
	s, _ := r.Context().Value(sessKey).(string)
	return s
}

type userHandler func(w http.ResponseWriter, r *http.Request, u *store.User)

func (s *Server) user(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			writeErr(w, http.StatusUnauthorized, "please sign in")
			return
		}
		h(w, r, u)
	}
}

func (s *Server) admin(h userHandler) http.HandlerFunc {
	return s.user(func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if !u.IsAdmin {
			writeErr(w, http.StatusForbidden, "only admins can do that")
			return
		}
		h(w, r, u)
	})
}

// voiceOn refuses voice requests when this build has no voice support.
func (s *Server) voiceOn(h userHandler) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if s.Voice == nil {
			writeErr(w, http.StatusNotFound, "voice isn't available here")
			return
		}
		h(w, r, u)
	}
}

// apiUser is like user but answers in OpenAI's error format.
func (s *Server) apiUser(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Missing or wrong API key. Make one in CoffeeTalk under Account → API keys.","type":"authentication_error"}}`))
			return
		}
		h(w, r, u)
	}
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		return errors.New("couldn't read the request")
	}
	return nil
}

func ok(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) }

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	if strings.HasPrefix(p, "api/") || strings.HasPrefix(p, "v1/") {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if p == "" {
		p = "index.html"
	}
	if _, err := fs.Stat(s.static, p); err != nil {
		// Big libraries (Mermaid) are kept compressed and sent as they are.
		if gz, err := fs.ReadFile(s.static, p+".gz"); err == nil {
			serveGzipped(w, r, p, gz)
			return
		}
		// A library or model this copy was built without (the F-Droid edition leaves out the
		// prebuilt WebAssembly ones) is missing, not a page of the app.
		if strings.HasPrefix(p, "vendor/") || strings.HasPrefix(p, "wake/") {
			http.NotFound(w, r)
			return
		}
		p = "index.html" // the app handles its own pages
	}
	if p == "index.html" || strings.HasSuffix(p, ".webmanifest") {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if p == "preview.html" {
		previewHeaders(w.Header())
	}
	http.ServeFileFS(w, r, s.static, p)
}

// previewHeaders sandbox the page that shows web pages a model wrote. Whatever it holds runs as
// a page of nowhere (no allow-same-origin), so it can't see CoffeeTalk's cookies or ask
// CoffeeTalk for anything as you, and it can't take over the window. It may load scripts,
// styles and pictures from the internet (a chart library, say), as such pages often do.
func previewHeaders(h http.Header) {
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval' https: data: blob:; "+
		"style-src 'unsafe-inline' https: data:; img-src https: data: blob:; font-src https: data:; media-src https: data: blob:; "+
		"connect-src https:; frame-src https: data: blob:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'; "+
		"sandbox allow-scripts allow-modals allow-popups")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Cache-Control", "no-cache")
}

// serveGzipped sends a file kept gzip-compressed, unpacking it for the rare browser that can't.
func serveGzipped(w http.ResponseWriter, r *http.Request, name string, gz []byte) {
	h := w.Header()
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		h.Set("Content-Type", ct)
	}
	h.Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		h.Set("Content-Length", strconv.Itoa(len(gz)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(gz)
		}
		return
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = io.Copy(w, zr)
}

// Logf prints a log line.
func Logf(format string, a ...any) { log.Printf(format, a...) }
