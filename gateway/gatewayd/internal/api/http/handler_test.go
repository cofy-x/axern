package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
)

func TestHandlerServesHealth(t *testing.T) {
	recorder := httptest.NewRecorder()
	New(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestHandlerRejectsRemovedServiceRoutes(t *testing.T) {
	recorder := httptest.NewRecorder()
	New(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/svc/default/svc-1/8080", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestHandlerAccessLogClassifiesHTTPResults(t *testing.T) {
	logger := logrus.StandardLogger()
	oldHooks := logger.ReplaceHooks(make(logrus.LevelHooks))
	t.Cleanup(func() { logger.ReplaceHooks(oldHooks) })
	hook := logtest.NewGlobal()
	handler := New(NewTerminal(nil, TerminalOptions{}, nil))
	for _, tc := range []struct {
		path   string
		status int
		class  string
	}{
		{"/healthz", http.StatusOK, "none"},
		{"/missing", http.StatusNotFound, "not_found"},
		{"/terminal/allocation/test", http.StatusUnauthorized, "unauthorized"},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
		entry := hook.LastEntry()
		if response.Code != tc.status || entry == nil || entry.Data["status"] != tc.status || entry.Data["error_class"] != tc.class {
			t.Errorf("%s: response = %d, access log = %v, want status %d and class %q", tc.path, response.Code, entry, tc.status, tc.class)
		}
		hook.Reset()
	}
}
