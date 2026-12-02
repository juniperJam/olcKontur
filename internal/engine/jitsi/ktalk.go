// ai-generated: guest bootstrap for use in the user's test room.
package jitsi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	j "github.com/zarazaex69/j"
)

//nolint:gochecknoglobals // shared immutable room key matcher
var roomKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type ktalkAdmission struct {
	websocket *url.URL
	room      string
}

func (s *Session) joinKtalk(ctx context.Context) (*j.Session, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("ktalk cookie jar: %w", err)
	}
	client := *s.httpClient
	client.Jar = jar
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if client.Transport == nil {
		client.Transport = http.DefaultTransport
	}
	room := &url.URL{Scheme: "https", Host: s.host, Path: "/" + s.room}
	input, system, err := newGuest(ctx, &client, room)
	if err != nil {
		return nil, fmt.Errorf("ktalk guest admission: %w", err)
	}
	// Keep the app socket readable while Jitsi opens its independent session.
	s.goLaunch(func() {
		for {
			if _, _, err := system.Read(s.runCtx); err != nil {
				return
			}
		}
	})
	client.Transport = ktalkTransport{input: input, base: client.Transport}
	session, err := j.JoinMUC(ctx, j.Config{Host: s.host, Room: input.room, Nick: s.name, HTTPClient: &client})
	if err != nil {
		_ = system.CloseNow()
		return nil, ktalkJoinError(err)
	}
	if old := s.ktalkWS.Swap(system); old != nil {
		_ = old.CloseNow()
	}
	if s.closed.Load() {
		if s.ktalkWS.CompareAndSwap(system, nil) {
			_ = system.CloseNow()
		}
		_ = session.Close()
		return nil, ErrSessionClosed
	}
	return session, nil
}

func ktalkJoinError(err error) error {
	stage, _, _ := strings.Cut(err.Error(), ":")
	switch stage {
	case "xmpp dial", "allocate focus", "discover services", "join muc":
		return fmt.Errorf("ktalk: %s failed", stage)
	default:
		return errors.New("ktalk: XMPP admission failed")
	}
}

type ktalkTransport struct {
	input ktalkAdmission
	base  http.RoundTripper
}

func (t ktalkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.Host != t.input.websocket.Host {
		return t.base.RoundTrip(req)
	}
	switch {
	case req.URL.Path == "/config.js":
		const config = "config.hosts.domain = 'meet.jitsi';\nconfig.hosts.muc = 'muc.meet.jitsi';\n"
		return &http.Response{
			StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(config)), Request: req,
		}, nil
	case req.URL.Path == "/xmpp-websocket" && strings.EqualFold(req.Header.Get("Upgrade"), "websocket"):
		upgrade := req.Clone(req.Context())
		endpoint := *t.input.websocket
		endpoint.Scheme = "https"
		upgrade.URL = &endpoint
		return t.base.RoundTrip(upgrade)
	default:
		return t.base.RoundTrip(req)
	}
}

func newGuest(ctx context.Context, client *http.Client, room *url.URL) (ktalkAdmission, *websocket.Conn, error) {
	var info struct {
		ConferenceID   string `json:"conferenceId"`
		AllowAnonymous bool   `json:"allowAnonymous"`
		EnableLobby    bool   `json:"enableLobby"`
	}
	if err := guestJSON(ctx, client, room.Host, "room metadata", "/api/rooms"+room.Path, "", nil, &info); err != nil {
		return ktalkAdmission{}, nil, err
	}
	if !info.AllowAnonymous || info.EnableLobby || !roomKey.MatchString(info.ConferenceID) {
		return ktalkAdmission{}, nil, errors.New("room is not ready for a guest probe without lobby or PIN")
	}

	var login struct {
		Token string `json:"token"`
	}
	body := map[string]any{
		"name": "olc-go-poc", "anonymousSecret": rand.Text()[:15], "consentOnCreate": true,
	}
	if err := guestJSON(ctx, client, room.Host, "guest session", "/api/authorize/session", "", body, &login); err != nil {
		return ktalkAdmission{}, nil, err
	}
	if login.Token == "" || strings.ContainsAny(login.Token, "\r\n") {
		return ktalkAdmission{}, nil, errors.New("guest session did not return a usable token")
	}

	if err := guestJSON(ctx, client, room.Host, "guest context", "/api/context", login.Token, nil, nil); err != nil {
		return ktalkAdmission{}, nil, err
	}
	system, err := connectGuestSystem(ctx, client, room.Host, strings.TrimPrefix(room.Path, "/"), login.Token)
	if err != nil {
		return ktalkAdmission{}, nil, err
	}
	values := url.Values{"room": {info.ConferenceID}, "sessionToken": {login.Token}}
	endpoint := &url.URL{
		Scheme: "wss", Host: room.Host, Path: "/jitsi/xmpp-websocket", RawQuery: values.Encode(),
	}
	return ktalkAdmission{websocket: endpoint, room: info.ConferenceID}, system, nil
}

func guestJSON(ctx context.Context, client *http.Client, host, stage, path, token string, body, result any) error {
	method := http.MethodGet
	var input io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s: could not encode request", stage)
		}
		method, input = http.MethodPost, bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://"+host+path, input)
	if err != nil {
		return fmt.Errorf("%s: could not create request", stage)
	}
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Session "+token)
	}
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: request failed", stage)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", stage, response.StatusCode)
	}
	if result != nil && json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(result) != nil {
		return fmt.Errorf("%s: invalid JSON response", stage)
	}
	return nil
}

func connectGuestSystem(ctx context.Context, client *http.Client, host, room, token string) (*websocket.Conn, error) {
	conn, response, err := websocket.Dial(ctx, "wss://"+host+"/system/ws", &websocket.DialOptions{
		HTTPClient: client, HTTPHeader: http.Header{"Origin": {"https://" + host}},
	})
	if err != nil {
		if response != nil {
			return nil, fmt.Errorf("system WebSocket: HTTP %d", response.StatusCode)
		}
		return nil, errors.New("system WebSocket: opening failed")
	}

	session, err := systemRequest(ctx, conn, "", "connect", map[string]string{"clientType": "Web"})
	if err != nil || session.SessionID == "" {
		conn.CloseNow()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("system WebSocket: missing session ID")
	}
	if _, err := systemRequest(ctx, conn, session.SessionID, "message_subscribe", map[string]string{"topic": "personal"}); err != nil {
		conn.CloseNow()
		return nil, err
	}
	if _, err := systemRequest(ctx, conn, session.SessionID, "auth", map[string]string{"signInToken": token}); err != nil {
		conn.CloseNow()
		return nil, err
	}
	if _, err := systemRequest(ctx, conn, session.SessionID, "chat_join", map[string]any{"name": room, "popup": false}); err != nil {
		conn.CloseNow()
		return nil, err
	}
	return conn, nil
}

type systemResponse struct {
	SessionID string `json:"sessionId"`
}

func systemRequest(ctx context.Context, conn *websocket.Conn, session, action string, data any) (systemResponse, error) {
	requestID := rand.Text()[:15]
	request := map[string]any{
		"a": action, "reqId": requestID, "data": data,
	}
	if session != "" {
		request["session"] = session
	}
	if err := wsjson.Write(ctx, conn, request); err != nil {
		return systemResponse{}, fmt.Errorf("system WebSocket: %s request failed", action)
	}

	for {
		var reply struct {
			RequestID string          `json:"reqId"`
			ErrorCode int             `json:"errorCode"`
			Data      json.RawMessage `json:"data"`
		}
		if err := wsjson.Read(ctx, conn, &reply); err != nil {
			return systemResponse{}, fmt.Errorf("system WebSocket: %s response failed", action)
		}
		if reply.RequestID != requestID {
			continue
		}
		if reply.ErrorCode != 0 {
			return systemResponse{}, fmt.Errorf("system WebSocket: %s rejected (code %d)", action, reply.ErrorCode)
		}
		var result systemResponse
		if action == "connect" && json.Unmarshal(reply.Data, &result) != nil {
			return systemResponse{}, errors.New("system WebSocket: invalid connect response")
		}
		return result, nil
	}
}
