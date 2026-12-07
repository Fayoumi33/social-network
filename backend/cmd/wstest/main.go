// Temporary end-to-end verification harness. Deleted after the run.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const base = "http://localhost:8080"

var failures int

func check(ok bool, label string, detail ...interface{}) {
	if ok {
		fmt.Println("PASS:", label)
	} else {
		failures++
		fmt.Println("FAIL:", label, fmt.Sprint(detail...))
	}
}

type wsEvent struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type wsUser struct {
	name    string
	cookie  string
	id      string
	conn    *websocket.Conn
	events  chan wsEvent
	pending []wsEvent
}

func (u *wsUser) waitFor(eventType string, timeout time.Duration) (json.RawMessage, bool) {
	for i, e := range u.pending {
		if e.Type == eventType {
			u.pending = append(u.pending[:i], u.pending[i+1:]...)
			return e.Payload, true
		}
	}
	deadline := time.After(timeout)
	for {
		select {
		case e := <-u.events:
			if e.Type == eventType {
				return e.Payload, true
			}
			u.pending = append(u.pending, e)
		case <-deadline:
			return nil, false
		}
	}
}

func registerUser(name, email, first, last, pw string) (*wsUser, int, string) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("email", email)
	_ = w.WriteField("password", pw)
	_ = w.WriteField("first_name", first)
	_ = w.WriteField("last_name", last)
	_ = w.WriteField("dob", "1990-01-01")
	_ = w.WriteField("is_public", "true")
	w.Close()
	req, _ := http.NewRequest("POST", base+"/api/register", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("register request failed:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var body map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	u := &wsUser{name: name, events: make(chan wsEvent, 128)}
	for _, c := range resp.Cookies() {
		if c.Name == "session_id" {
			u.cookie = c.Name + "=" + c.Value
		}
	}
	u.id, _ = body["id"].(string)
	errMsg, _ := body["error"].(string)
	return u, resp.StatusCode, errMsg
}

func (u *wsUser) connect() {
	header := http.Header{"Cookie": {u.cookie}}
	conn, _, err := websocket.DefaultDialer.Dial("ws://localhost:8080/api/ws", header)
	if err != nil {
		fmt.Println(u.name, "ws dial failed:", err)
		os.Exit(1)
	}
	u.conn = conn
	go func() {
		for {
			var e wsEvent
			if err := conn.ReadJSON(&e); err != nil {
				return
			}
			u.events <- e
		}
	}()
}

func (u *wsUser) postJSON(path string, payload interface{}) (int, map[string]interface{}) {
	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", base+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", u.cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("postJSON failed:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var body map[string]interface{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &body)
	return resp.StatusCode, body
}

func (u *wsUser) postForm(path string, fields map[string]string) (int, map[string]interface{}) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	w.Close()
	req, _ := http.NewRequest("POST", base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Cookie", u.cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("postForm failed:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var body map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

func main() {
	suffix := fmt.Sprint(time.Now().UnixNano())

	// --- validation: spaces must be blocked ---
	_, code, msg := registerUser("bad1", "bad user"+suffix+"@test.com", "Alice", "Smith", "Passw0rd!")
	check(code == 400 && strings.Contains(msg, "space") || code == 400 && strings.Contains(msg, "invalid email"), "email with space rejected", code, " ", msg)

	_, code, msg = registerUser("bad2", "bad2"+suffix+"@test.com", "Ali ce", "Smith", "Passw0rd!")
	check(code == 400 && strings.Contains(msg, "cannot contain spaces"), "first name with space rejected", code, " ", msg)

	_, code, msg = registerUser("bad3", "bad3"+suffix+"@test.com", "Alice", "Sm ith", "Passw0rd!")
	check(code == 400 && strings.Contains(msg, "cannot contain spaces"), "last name with space rejected", code, " ", msg)

	_, code, msg = registerUser("bad4", "bad4"+suffix+"@test.com", "Alice", "Smith", "Pass w0rd!")
	check(code == 400 && strings.Contains(msg, "cannot contain spaces"), "password with space rejected", code, " ", msg)

	// --- two real users ---
	alice, code, msg := registerUser("alice", "alice"+suffix+"@test.com", "Alice", "Smith", "Passw0rd!")
	check(code == 201, "register alice", code, " ", msg)
	bob, code, msg := registerUser("bob", "bob"+suffix+"@test.com", "Bob", "Jones", "Passw0rd!")
	check(code == 201, "register bob", code, " ", msg)

	alice.connect()
	bob.connect()
	time.Sleep(300 * time.Millisecond)

	// --- realtime post ---
	code, post := bob.postForm("/api/posts", map[string]string{"content": "hello realtime", "privacy": "public"})
	check(code == 201, "bob creates post", code)
	postID, _ := post["id"].(string)

	payload, ok := alice.waitFor("post", 3*time.Second)
	check(ok, "alice receives live 'post' event")
	if ok {
		var p map[string]interface{}
		_ = json.Unmarshal(payload, &p)
		check(p["id"] == postID && p["content"] == "hello realtime", "post payload matches", string(payload))
		author, _ := p["author"].(map[string]interface{})
		check(author != nil && author["first_name"] == "Bob", "post payload has author")
	}

	// --- realtime reaction + notification ---
	code, reaction := alice.postJSON("/api/posts/"+postID+"/react", map[string]string{"type": "like"})
	check(code == 200, "alice likes post", code)
	check(reaction["like_count"] == float64(1) && reaction["my_reaction"] == "like", "react response has counts", fmt.Sprint(reaction))

	payload, ok = bob.waitFor("post_reaction", 3*time.Second)
	check(ok, "bob receives live 'post_reaction' event")
	if ok {
		var p map[string]interface{}
		_ = json.Unmarshal(payload, &p)
		check(p["post_id"] == postID && p["like_count"] == float64(1), "post_reaction payload", string(payload))
	}
	payload, ok = bob.waitFor("notification", 3*time.Second)
	check(ok, "bob receives live like notification")
	if ok {
		var n map[string]interface{}
		_ = json.Unmarshal(payload, &n)
		check(strings.Contains(fmt.Sprint(n["message"]), "liked your post"), "notification message", string(payload))
		check(n["type"] == "post_like", "notification type", fmt.Sprint(n["type"]))
	}

	// --- realtime comment ---
	code, _ = alice.postForm("/api/posts/"+postID+"/comments", map[string]string{"content": "nice post"})
	check(code == 201, "alice comments", code)
	payload, ok = bob.waitFor("comment", 3*time.Second)
	check(ok, "bob receives live 'comment' event")
	if ok {
		var c map[string]interface{}
		_ = json.Unmarshal(payload, &c)
		check(c["post_id"] == postID && c["content"] == "nice post", "comment payload", string(payload))
	}
	_, ok = bob.waitFor("notification", 3*time.Second)
	check(ok, "bob receives live comment notification")

	// --- realtime chat (bob is public so alice can DM) ---
	_ = alice.conn.WriteJSON(map[string]string{"receiver_id": bob.id, "content": "yo bob"})
	payload, ok = bob.waitFor("message", 3*time.Second)
	check(ok, "bob receives live chat message")
	if ok {
		var m map[string]interface{}
		_ = json.Unmarshal(payload, &m)
		check(m["content"] == "yo bob" && m["sender_id"] == alice.id, "chat payload", string(payload))
		sender, _ := m["sender"].(map[string]interface{})
		check(sender != nil && sender["first_name"] == "Alice", "chat payload has sender info")
	}
	_, ok = alice.waitFor("message", 3*time.Second)
	check(ok, "alice receives own message echo")

	// --- follow triggers live notification ---
	code, _ = alice.postJSON("/api/users/"+bob.id+"/follow", nil)
	check(code == 200, "alice follows bob", code)
	payload, ok = bob.waitFor("notification", 3*time.Second)
	check(ok, "bob receives live follow notification")

	fmt.Println("----")
	if failures > 0 {
		fmt.Println(failures, "FAILURES")
		os.Exit(1)
	}
	fmt.Println("ALL PASS")
}
