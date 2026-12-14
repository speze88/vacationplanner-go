package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultipleTeamMemberships(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	initDB(path)
	defer func() { db.Close() }()
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash, display_name) VALUES (1, 'alice', 'hash', 'Alice'), (2, 'bob', 'hash', 'Bob')`,
		`INSERT INTO teams (id, name) VALUES (1, 'Alpha'), (2, 'Beta'), (3, 'Private')`,
		`UPDATE users SET team_id = 1 WHERE id = 1`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	initDB(path)
	teams, err := getUserTeams(1)
	if err != nil || len(teams) != 1 || teams[0].ID != 1 {
		t.Fatalf("migration: %v %v", teams, err)
	}
	setMembers := func(team, body string, status int) {
		t.Helper()
		r := httptest.NewRequest("PUT", "/api/admin/teams/"+team+"/members", strings.NewReader(body))
		w := httptest.NewRecorder()
		handleAdminSetTeamMembers(w, r)
		if w.Code != status {
			t.Fatalf("members: %d %s", w.Code, w.Body.String())
		}
	}
	setMembers("2", `{"userIds":[1,1,2]}`, 200)
	teams, err = getUserTeams(1)
	if err != nil || len(teams) != 2 {
		t.Fatalf("multiple memberships: %v %v", teams, err)
	}
	setMembers("2", `{"userIds":[999]}`, 400)
	teams, _ = getUserTeams(1)
	if len(teams) != 2 {
		t.Fatal("invalid update must roll back")
	}
	token := createSession(1, "alice", false)
	for _, tc := range []struct {
		team   string
		status int
	}{{"1", 200}, {"2", 200}, {"3", 403}, {"bad", 400}} {
		r := httptest.NewRequest("GET", "/api/team/calendar?year=2026&teamId="+tc.team, nil)
		r.Header.Set("Cookie", "session="+token)
		w := httptest.NewRecorder()
		handleGetTeamCalendar(w, r)
		if w.Code != tc.status {
			t.Fatalf("calendar %s: %d %s", tc.team, w.Code, w.Body.String())
		}
		if tc.status == 200 {
			var data struct {
				TeamID int64 `json:"teamId"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || data.TeamID == 0 {
				t.Fatal("calendar response", err)
			}
		}
	}
	setMembers("1", `{"userIds":[]}`, 200)
	db.Close()
	initDB(path)
	teams, _ = getUserTeams(1)
	if len(teams) != 1 || teams[0].ID != 2 {
		t.Fatalf("restart restored removed membership: %v", teams)
	}
	w := httptest.NewRecorder()
	handleAdminDeleteTeam(w, httptest.NewRequest("DELETE", "/api/admin/teams/2", nil))
	teams, _ = getUserTeams(1)
	if len(teams) != 0 {
		t.Fatal("deleted team membership retained")
	}
}
