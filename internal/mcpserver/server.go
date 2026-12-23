// Package mcpserver is a Model Context Protocol server for Resotone. It speaks
// newline-delimited JSON-RPC 2.0 over stdio and turns each tool call into calls
// on the Resotone HTTP API, authenticated with an API key. It holds no content
// and no business rules: the API enforces roles, validation and versions.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// protocolVersions are the MCP revisions this server can speak, newest first.
var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const instructions = "Resotone content tools. Start with schema_get to learn the content types and fields. " +
	"Read with query/get/count, change with create, patch_fields, array_insert, array_patch. " +
	"Edits to a published document are live at once and need the publisher role; create makes a draft until publish. " +
	"Pass ifVersion (from get) on patches to detect a concurrent edit."

// Server answers MCP requests using a Client and a tool list.
type Server struct {
	client *Client
	tools  []Tool
	byName map[string]Tool
	log    *slog.Logger
}

// New returns a Server over c. log may be nil; it never receives arguments or
// results, only method names and tool names.
func New(c *Client, log *slog.Logger) *Server {
	tools := Tools(c)
	s := &Server{client: c, tools: tools, byName: make(map[string]Tool, len(tools)), log: log}
	for _, t := range tools {
		s.byName[t.Name] = t
	}
	return s
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

// maxLine caps one incoming JSON-RPC message.
const maxLine = 16 << 20

// Serve reads requests from in until EOF or ctx ends and writes responses to
// out. Requests are answered one at a time, in order. Only protocol messages go
// to out; anything diagnostic goes to the logger.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if resp := s.handleLine(ctx, []byte(line)); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

func (s *Server) handleLine(ctx context.Context, line []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return &rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParse, "parse error"}}
	}
	// No id means a notification: it is never answered.
	if len(req.ID) == 0 {
		return nil
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{codeInvalidRequest, "invalid request"}}
	}
	res, rerr := s.dispatch(ctx, req)
	if rerr != nil {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: rerr}
	}
	return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}
}

func (s *Server) dispatch(ctx context.Context, req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		return map[string]any{
			"protocolVersion": negotiate(p.ProtocolVersion),
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "resotone", "version": s.client.cfg.Version},
			"instructions":    instructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		list := make([]map[string]any, 0, len(s.tools))
		for _, t := range s.tools {
			list = append(list, t.listing())
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		return s.call(ctx, req.Params)
	}
	return nil, &rpcError{codeMethodNotFound, "method not found: " + req.Method}
}

func negotiate(asked string) string {
	for _, v := range protocolVersions {
		if v == asked {
			return v
		}
	}
	return protocolVersions[0]
}

// maxResult caps the text of one tool result so a large document list does not
// flood the agent's context; the notice says how to narrow it.
const maxResult = 200 << 10

func (s *Server) call(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{codeInvalidParams, "tools/call needs a name"}
	}
	tool, ok := s.byName[p.Name]
	if !ok {
		return nil, &rpcError{codeInvalidParams, "unknown tool: " + p.Name}
	}
	if s.log != nil {
		s.log.Info("tool_call", "tool", p.Name)
	}
	args := p.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	out, err := tool.Handler(ctx, args)
	if err != nil {
		return toolResult(explain(err), true), nil
	}
	b, merr := json.Marshal(out)
	if merr != nil {
		return toolResult("internal error: result could not be encoded", true), nil
	}
	text := string(b)
	if len(text) > maxResult {
		text = text[:maxResult] + fmt.Sprintf("\n[truncated at %d bytes: narrow the request with fields, filter or limit]", maxResult)
	}
	return toolResult(text, false), nil
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
}
