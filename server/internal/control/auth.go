package control

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

// Token is one bearer token the API accepts: a name, which the audit lines
// and the punishment records carry, and the secret, which nothing logs.
type Token struct {
	Name   string
	secret [sha256.Size]byte
}

// MinSecretLen is the shortest secret a token file may hold.
const MinSecretLen = 16

// DefaultTokenName names a token file line that gives no name.
const DefaultTokenName = "default"

// ParseTokens reads a token file's text: one token per line, "name:secret"
// or a bare secret (named DefaultTokenName); blank lines and lines starting
// with # are skipped. A secret is at least MinSecretLen characters with no
// space; a name is 1-32 of [A-Za-z0-9_.-]; names are unique. No token at
// all is an error. Errors name the line, never the secret.
func ParseTokens(text []byte) ([]Token, error) {
	var out []Token
	names := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(text))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, secret, named := strings.Cut(line, ":")
		if !named {
			name, secret = DefaultTokenName, line
		}
		if !nameOK(name) {
			return nil, fmt.Errorf("token file line %d: the name must be 1-32 of A-Z a-z 0-9 _ . -", n)
		}
		if len(secret) < MinSecretLen || strings.ContainsAny(secret, " \t") {
			return nil, fmt.Errorf("token file line %d (%s): the secret must be at least %d characters with no space", n, name, MinSecretLen)
		}
		if names[name] {
			return nil, fmt.Errorf("token file line %d: the name %s is used twice", n, name)
		}
		names[name] = true
		out = append(out, Token{Name: name, secret: sha256.Sum256([]byte(secret))})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("token file: %w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("token file: no token in it")
	}
	return out, nil
}

func nameOK(s string) bool {
	if len(s) < 1 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == '-':
		default:
			return false
		}
	}
	return true
}

// LoadTokens reads the token file at path. It also reports whether the file
// can be read by its group or others (the caller warns: the file is a
// secret).
func LoadTokens(path string) (tokens []Token, open bool, err error) {
	if path == "" {
		return nil, false, errors.New("no token file: -control-token-file is required when -control-addr is set")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, false, fmt.Errorf("token file: %w", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("token file: %w", err)
	}
	tokens, err = ParseTokens(b)
	return tokens, st.Mode().Perm()&0o077 != 0, err
}

// match is the token whose secret presented is, compared in constant time
// against every token (the hashes make the lengths equal).
func match(tokens []Token, presented string) (Token, bool) {
	h := sha256.Sum256([]byte(presented))
	var found Token
	ok := 0
	for _, t := range tokens {
		if subtle.ConstantTimeCompare(h[:], t.secret[:]) == 1 {
			found = t
			ok = 1
		}
	}
	return found, ok == 1
}

// bearer is the token an Authorization header carries, "" for none.
func bearer(header string) string {
	scheme, tok, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(tok)
}

// CheckAddr refuses an address the API must not listen on: anything but a
// loopback address (127.0.0.0/8, ::1, "localhost") unless allowRemote. A
// port is required; an empty host ("all interfaces") is not loopback.
func CheckAddr(addr string, allowRemote bool) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("-control-addr %q: %v (want host:port, e.g. 127.0.0.1:9470)", addr, err)
	}
	if port == "" {
		return fmt.Errorf("-control-addr %q: no port", addr)
	}
	if allowRemote {
		return nil
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("-control-addr %q is not a loopback address: the control API has no TLS and is meant for this machine only "+
		"(set -control-allow-remote to listen there anyway, behind your own TLS and firewall)", addr)
}
