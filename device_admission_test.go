package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mikaelstaldal/go-server-common/devicegrant"
	"github.com/mikaelstaldal/mycal/internal/repository"
	"github.com/mikaelstaldal/mycal/internal/token"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceAdmissionProxyAndRecovery(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		t.Run(map[bool]string{false: "untrusted", true: "trusted"}[trusted], func(t *testing.T) {
			db, err := repository.OpenDB(filepath.Join(t.TempDir(), "db"), 5000)
			require.NoError(t, err)
			defer db.Close()
			store := &token.Store{DB: db}
			grant := store.DeviceGrant("http://localhost:8080/device-approval.html")
			mux := http.NewServeMux()
			token.MountDeviceGrant(mux, grant)
			mux.HandleFunc("GET /other", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
			opts := httpServerOptions{addr: "127.0.0.1", port: 8080, publicURL: "http://localhost:8080", tokenStore: store}
			if trusted {
				opts.trustedProxies = []string{"127.0.0.1/32", "10.0.0.0/8"}
			}
			h, err := buildHTTPHandler(mux, opts)
			require.NoError(t, err)
			send := func(method, path, body, forward string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body))
				r.RemoteAddr = "127.0.0.1:1234"
				r.Header.Set("X-Forwarded-For", forward)
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}
			for i := 0; i < 3; i++ {
				require.Equal(t, 200, send("POST", "/api/v1/oauth/device_authorization", "client_id=mycal-token&name=test", "192.0.2.1").Code)
			}
			assert.Equal(t, 429, send("POST", "/api/v1/oauth/device_authorization", "client_id=mycal-token&name=test", "192.0.2.1").Code)
			expected := 429
			if trusted {
				expected = 200
			}
			assert.Equal(t, expected, send("POST", "/api/v1/oauth/device_authorization", "client_id=mycal-token&name=test", "192.0.2.2").Code)
			if trusted {
				assert.Equal(t, 200, send("POST", "/api/v1/oauth/device_authorization", "client_id=mycal-token&name=chain", "192.0.2.3, 10.0.0.1").Code)
			}
			expected = 204
			if trusted {
				expected = 400
			}
			assert.Equal(t, expected, send("GET", "/other", "", "malformed").Code)
			w := send("GET", "/api/v1/oauth/device/pending", "", "192.0.2.1")
			require.Equal(t, 200, w.Code)
			var pending []devicegrant.Request
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &pending))
			require.NotEmpty(t, pending)
			assert.Equal(t, 200, send("POST", "/api/v1/oauth/device/clear-pending", "", "192.0.2.1").Code)
			assert.JSONEq(t, "[]", send("GET", "/api/v1/oauth/device/pending", "", "192.0.2.1").Body.String())
		})
	}
}

func TestTrustedProxyStartupValidation(t *testing.T) {
	for _, cidr := range []string{"garbage", "0.0.0.0/0", "::/0"} {
		_, err := buildHTTPHandler(http.NewServeMux(), httpServerOptions{trustedProxies: []string{cidr}})
		require.Error(t, err)
	}
}

func TestDeviceIssuanceQuotaPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db, err := repository.OpenDB(path, 5000)
	require.NoError(t, err)
	now := time.Now().UTC()
	for i := 0; i < 7; i++ {
		if i == 6 {
			require.NoError(t, db.Close())
			db, err = repository.OpenDB(path, 5000)
			require.NoError(t, err)
		}
		grant := (token.Store{DB: db}).DeviceGrant("http://localhost/device-approval.html")
		grant.Now = func() time.Time { return now }
		r := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"client_id": {"mycal-token"}, "name": {"test"}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = "192.0.2.1:1"
		w := httptest.NewRecorder()
		grant.Authorize(w, r)
		expected := 200
		if i == 6 {
			expected = 429
		}
		require.Equal(t, expected, w.Code, w.Body.String())
		if i < 6 {
			w = httptest.NewRecorder()
			grant.ClearPending(w, httptest.NewRequest("POST", "/", nil))
			require.Equal(t, 200, w.Code)
		}
	}
	require.NoError(t, db.Close())
}

func TestDeviceConfiguredBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name       string
		limit      int
		status     string
		globalRate bool
	}{
		{"global pending", 10, "pending", false}, {"retained", 100, "approved", false}, {"global issuance", 30, "denied", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := repository.OpenDB(filepath.Join(t.TempDir(), "db"), 5000)
			require.NoError(t, err)
			defer db.Close()
			grant := (token.Store{DB: db}).DeviceGrant("http://localhost/device-approval.html")
			now := time.Now().UTC().Truncate(time.Second)
			grant.Now = func() time.Time { return now }
			for i := 0; i <= tc.limit; i++ {
				r := httptest.NewRequest("POST", "/", strings.NewReader("client_id=mycal-token&name=test"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.RemoteAddr = fmt.Sprintf("192.0.2.%d:1", i+1)
				w := httptest.NewRecorder()
				grant.Authorize(w, r)
				expected := 200
				if i == tc.limit {
					expected = 429
				}
				require.Equal(t, expected, w.Code, w.Body.String())
				if i < tc.limit && tc.status != "pending" {
					_, err = db.Exec("UPDATE device_authorizations SET status=?", tc.status)
					require.NoError(t, err)
				}
				// Isolate retained capacity from the independent issuance quota.
				if !tc.globalRate {
					_, err = db.Exec("DELETE FROM device_authorization_rates")
					require.NoError(t, err)
				}
			}
		})
	}
}

func TestDeviceRequesterNormalization(t *testing.T) {
	for _, addresses := range [][]string{{"192.0.2.1:1", "[::ffff:192.0.2.1]:1"}, {"[2001:db8:1:2::1]:1", "[2001:db8:1:2::2]:1"}} {
		t.Run(addresses[0], func(t *testing.T) {
			db, err := repository.OpenDB(filepath.Join(t.TempDir(), "db"), 5000)
			require.NoError(t, err)
			defer db.Close()
			grant := (token.Store{DB: db}).DeviceGrant("http://localhost/device-approval.html")
			for i := 0; i < 4; i++ {
				r := httptest.NewRequest("POST", "/", strings.NewReader("client_id=mycal-token&name=test"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.RemoteAddr = addresses[i%2]
				w := httptest.NewRecorder()
				grant.Authorize(w, r)
				expected := 200
				if i == 3 {
					expected = 429
				}
				require.Equal(t, expected, w.Code, w.Body.String())
			}
		})
	}
}

func TestAdmissionMigrationPreservesGrantAndToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db, err := repository.OpenDB(path, 5000)
	require.NoError(t, err)
	store := token.Store{DB: db}
	_, secret, err := store.Create("existing", time.Now().Add(time.Hour), []int64{0})
	require.NoError(t, err)
	grant := store.DeviceGrant("http://localhost/device-approval.html")
	r := httptest.NewRequest("POST", "/", strings.NewReader("client_id=mycal-token&name=existing"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	grant.Authorize(w, r)
	require.Equal(t, 200, w.Code)
	_, err = db.Exec("DROP TABLE device_authorization_rates; UPDATE events SET title=title; PRAGMA user_version=7")
	require.NoError(t, err)
	require.NoError(t, db.Close())
	db, err = repository.OpenDB(path, 5000)
	require.NoError(t, err)
	defer db.Close()
	_, err = (token.Store{DB: db}).Validate(secret)
	require.NoError(t, err)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM device_authorizations WHERE name='existing'").Scan(&count))
	assert.Equal(t, 1, count)
}

func TestDeviceRecoveryExpiredRows(t *testing.T) {
	db, err := repository.OpenDB(filepath.Join(t.TempDir(), "db"), 5000)
	require.NoError(t, err)
	defer db.Close()
	grant := (token.Store{DB: db}).DeviceGrant("http://localhost/device-approval.html")
	for i := 0; i < 3; i++ {
		r := httptest.NewRequest("POST", "/", strings.NewReader("client_id=mycal-token&name=test"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		grant.Authorize(w, r)
		require.Equal(t, 200, w.Code)
	}
	_, err = db.Exec(`UPDATE device_authorizations SET expires_at='2000-01-01T00:00:00Z' WHERE rowid=(SELECT min(rowid) FROM device_authorizations)`)
	require.NoError(t, err)
	w := httptest.NewRecorder()
	grant.Pending(w, httptest.NewRequest("GET", "/", nil))
	var pending []devicegrant.Request
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &pending))
	require.Len(t, pending, 2)
	w = httptest.NewRecorder()
	grant.ClearPending(w, httptest.NewRequest("POST", "/", nil))
	assert.JSONEq(t, `{"cleared":2}`, w.Body.String())
	w = httptest.NewRecorder()
	grant.ClearPending(w, httptest.NewRequest("POST", "/", nil))
	assert.JSONEq(t, `{"cleared":0}`, w.Body.String())
}
