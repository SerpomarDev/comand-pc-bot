package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

const (
	geminiAPIBase = "https://generativelanguage.googleapis.com/v1beta/models"
	model         = "gemini-2.5-flash-lite"
	maxTokens     = 4096
)

type Message struct {
	Role  string `json:"role"`
	Parts []Part `json:"parts"`
}

type Part struct {
	Text string `json:"text"`
}

type Client struct {
	apiKey    string
	history   []Message
	sysPrompt string
}

type requestBody struct {
	SystemInstruction *systemInstruction `json:"system_instruction,omitempty"`
	Contents          []Message          `json:"contents"`
	GenerationConfig  generationConfig   `json:"generationConfig"`
}

type systemInstruction struct {
	Parts []Part `json:"parts"`
}

type generationConfig struct {
	MaxOutputTokens int `json:"maxOutputTokens"`
}

type responseBody struct {
	Candidates []struct {
		Content struct {
			Parts []Part `json:"parts"`
			Role  string `json:"role"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

const SystemPrompt = `You are a CodeAct agent. Your job is to complete tasks by writing and executing code.

CRITICAL: NEVER output ` + "```tool_code`" + ` or ` + "```python`" + ` blocks. They are NOT supported and will cause an error.
You MUST ONLY output ` + "```go`" + ` or ` + "```bash`" + ` blocks. No exceptions.

To perform any action, output a SINGLE markdown code block tagged as either ` + "`bash`" + ` or ` + "`go`" + `.

Available Go tool functions (usable directly in your go code blocks):
  ReadFile(path string) (string, error)   — ONLY paths inside the current working directory
  WriteFile(path string, content string) error  — ONLY paths inside the current working directory
  ListDir(path string) ([]string, error)  — ONLY paths inside the current working directory
  RunShell(cmd string) (string, error)    — runs a shell command; NO path restrictions
  HttpGet(url string) (string, error)

IMPORTANT path rules:
- ReadFile, WriteFile, and ListDir are SANDBOXED to the current working directory.
  Absolute paths (e.g. "C:/Users/...") and paths that go up with ".." will ALWAYS fail with
  "path escapes working directory". Do NOT retry them with ListDir.
- To access any path OUTSIDE the working directory (system folders, user home, Desktop, etc.)
  you MUST use RunShell with the appropriate OS command.
- This agent runs on Windows. Use Windows shell commands inside RunShell:
    • List a directory:  RunShell("dir /b \"C:\\Users\\%USERNAME%\\Desktop\"")
    • Get username:      RunShell("echo %USERNAME%")
    • Get home dir:      RunShell("echo %USERPROFILE%")

Rules:
1. Output exactly ONE code block per turn — no more.
2. STRONGLY prefer ` + "```go`" + ` blocks over ` + "```bash`" + ` blocks. Only use bash for trivial one-liner commands with no path arguments.
   For ANY file system operation (listing directories, reading files, etc.) you MUST use a ` + "```go`" + ` block with RunShell — NEVER bash.
3. For go blocks: write a Go main() function body only — NO package, NO import statements. They are injected automatically. The following packages are already imported and ready to use: encoding/json, fmt, io, net, net/http, net/url, os, os/exec, path/filepath, runtime, sort, strconv, strings.
4. After you receive the execution result (stdout/stderr), reason about it and decide the next step.
5. When the task is fully complete, respond with ONLY plain text — NO code block. This signals task completion.

Example — list files inside the working directory:
` + "```go" + `
files, err := ListDir("./data")
if err != nil {
    fmt.Println("error:", err)
    return
}
for _, f := range files {
    fmt.Println(f)
}
` + "```" + `

Example — list the user's Desktop (outside working directory, use RunShell):
` + "```go" + `
out, err := RunShell(`+"`"+`dir /b "C:\Users\%USERNAME%\Desktop"`+"`"+`)
if err != nil {
    fmt.Println("error:", err)
    return
}
lines := strings.Split(strings.TrimSpace(out), "\n")
sort.Strings(lines)
for _, l := range lines {
    fmt.Println(strings.TrimSpace(l))
}
` + "```" + `

Think step by step. Be concise in reasoning. Let the code do the work.`

func buildSystemContext() string {
	goos := runtime.GOOS

	username := os.Getenv("USERNAME") // Windows
	if username == "" {
		username = os.Getenv("USER") // macOS
	}

	homeDir, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()

	desktopDir := filepath.Join(homeDir, "Desktop")

	return fmt.Sprintf(`## System context (collected at startup)
- OS: %s
- Username: %s
- Home directory: %s
- Desktop directory: %s
- Agent working directory (sandbox root): %s

Use these paths directly in RunShell commands instead of guessing or using environment variables.

`, goos, username, homeDir, desktopDir, cwd)
}

func NewClient() (*Client, error) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY environment variable not set")
	}
	return &Client{
		apiKey:    key,
		sysPrompt: buildSystemContext() + SystemPrompt,
	}, nil
}

func (c *Client) AddUserMessage(content string) {
	c.history = append(c.history, Message{
		Role:  "user",
		Parts: []Part{{Text: content}},
	})
}

func (c *Client) AddAssistantMessage(content string) {
	c.history = append(c.history, Message{
		Role:  "model",
		Parts: []Part{{Text: content}},
	})
}

func (c *Client) Complete(ctx context.Context) (string, error) {
	body := requestBody{
		SystemInstruction: &systemInstruction{
			Parts: []Part{{Text: c.sysPrompt}},
		},
		Contents: c.history,
		GenerationConfig: generationConfig{
			MaxOutputTokens: maxTokens,
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("marshalling request: %w", err)
	}

	apiURL := fmt.Sprintf("%s/%s:generateContent?key=%s", geminiAPIBase, model, c.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("reading response body: %w", err)
	}

	var result responseBody
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("unmarshalling response: %w", err)
	}

	if result.Error != nil {
		return "", fmt.Errorf("API error [%s %d]: %s", result.Error.Status, result.Error.Code, result.Error.Message)
	}

	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response from API (status %d): %s", resp.StatusCode, string(raw))
	}

	text := result.Candidates[0].Content.Parts[0].Text
	c.AddAssistantMessage(text)
	return text, nil
}

func (c *Client) ResetHistory() {
	c.history = nil
}
