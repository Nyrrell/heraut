package logging

import (
	"net/url"
	"testing"
)

func TestRedactURL(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"/healthz", "/healthz"},
		{"/message?token=AbCdEf123", "/message?token=***"},
		{"/message?TOKEN=AbCdEf123", "/message?TOKEN=***"},
		{"/message?%74oken=AbCdEf123", "/message?%74oken=***"},
		{"/message?priority=5&token=AbC&title=x", "/message?priority=5&token=***&title=x"},
		{"/message?token=a&token=b", "/message?token=***&token=***"},
		{"/message?token", "/message?token"},
		{"/message?token=%zz", "/message?token=***"},
		{"/api/webhooks/123/SeCrEt", "/api/webhooks/123/***"},
		{"/api/webhooks/123/SeCrEt?wait=true", "/api/webhooks/123/***?wait=true"},
		{"/api/webhooks/123/SeCrEt/extra", "/api/webhooks/123/***/extra"},
		{"/api/webhooks/123", "/api/webhooks/123"},
		{"/api/webhooks/123/", "/api/webhooks/123/"},
		{"//api/webhooks/123/SeCrEt", "//api/webhooks/123/***"},
		{"/api/./webhooks/123/SeCrEt", "/api/./webhooks/123/***"},
		{"/api//webhooks/123/SeCrEt", "/api//webhooks/123/***"},
		{"/API/Webhooks/123/SeCrEt", "/API/Webhooks/123/***"},
		{"/api/%77ebhooks/123/SeCrEt", "/api/%77ebhooks/123/***"},
		{"/x/../api/webhooks/123/SeCrEt", "/x/../api/webhooks/123/***"},
		{"/api/v1/messages", "/api/v1/messages"},
		{"/api/v1/auth/callback?code=AuThCoDe&state=StAtE", "/api/v1/auth/callback?code=***&state=***"},
		{"/api/v1/auth/login-link?code=ReScUe", "/api/v1/auth/login-link?code=***"},
	}
	for _, tt := range tests {
		// As the server reads a request line (url.Parse would take "//api" for a host).
		u, err := url.ParseRequestURI(tt.in)
		if err != nil {
			t.Fatalf("parse %q: %v", tt.in, err)
		}
		if got := RedactURL(u); got != tt.want {
			t.Errorf("RedactURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
