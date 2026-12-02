// Package ktalk validates room links for the Kontur Talk adapter.
// ai-generated: the provider and room validation.
package ktalk

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/openlibrecommunity/olcrtc/internal/auth"
)

// ErrRoomURL indicates that the link is outside the supported guest flow.
var ErrRoomURL = errors.New("ktalk: expected a Kontur Talk HTTPS room link without PIN or invitation parameters")

//nolint:gochecknoglobals // shared immutable room key matcher
var roomKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Provider supplies a room to the Jitsi engine's Kontur Talk adapter.
type Provider struct{}

func (Provider) Engine() string { return "jitsi" }

func (Provider) DefaultServiceURL() string { return "" }

func (Provider) Issue(_ context.Context, cfg auth.Config) (auth.Credentials, error) {
	room, err := url.Parse(strings.TrimSpace(cfg.RoomURL))
	if err != nil || room.Scheme != "https" || !strings.HasSuffix(room.Hostname(), ".ktalk.ru") ||
		room.User != nil || room.Port() != "" || room.Fragment != "" || room.RawQuery != "" ||
		!roomKey.MatchString(strings.TrimPrefix(room.Path, "/")) {
		return auth.Credentials{}, ErrRoomURL
	}
	return auth.Credentials{URL: room.Host, Extra: map[string]string{
		"room":  strings.TrimPrefix(room.Path, "/"),
		"ktalk": "1",
	}}, nil
}
