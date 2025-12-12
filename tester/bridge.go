package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
)

type Store struct {
	mu     sync.RWMutex
	kv     map[string]string
	hashes map[string]map[string]string
}

func NewStore() *Store {
	return &Store{
		kv:     make(map[string]string),
		hashes: make(map[string]map[string]string),
	}
}

func (s *Store) Set(key, val string) { s.mu.Lock(); defer s.mu.Unlock(); s.kv[key] = val }
func (s *Store) Get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	val, ok := s.kv[key]
	return val, ok
}
func (s *Store) HSet(hash, field, val string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.hashes[hash]
	if !ok {
		m = make(map[string]string)
		s.hashes[hash] = m
	}
	m[field] = val
}
func (s *Store) HGet(hash, field string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.hashes[hash]
	if !ok {
		return "", false
	}
	v, ok := m[field]
	return v, ok
}
func (s *Store) Del(keys ...string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, k := range keys {
		if _, ok := s.kv[k]; ok {
			delete(s.kv, k)
			count++
		}
		if _, ok := s.hashes[k]; ok {
			delete(s.hashes, k)
			count++
		}
	}
	return count
}

func main() {
	store := NewStore()

	http.Handle("/", http.FileServer(http.Dir("./static")))

	http.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		cmd := r.URL.Query().Get("cmd")
		args := r.URL.Query()["arg"]

		var resp string
		switch cmd {
		case "PING":
			resp = "PONG"
		case "ECHO":
			if len(args) > 0 {
				resp = args[0]
			}
		case "SET":
			if len(args) >= 2 {
				store.Set(args[0], args[1])
				resp = "OK"
			} else {
				resp = "ERR wrong number of args"
			}
		case "GET":
			if len(args) >= 1 {
				if v, ok := store.Get(args[0]); ok {
					resp = v
				} else {
					resp = "(nil)"
				}
			} else {
				resp = "ERR wrong number of args"
			}
		case "HSET":
			if len(args) >= 3 {
				store.HSet(args[0], args[1], args[2])
				resp = "1"
			} else {
				resp = "ERR wrong number of args"
			}
		case "HGET":
			if len(args) >= 2 {
				if v, ok := store.HGet(args[0], args[1]); ok {
					resp = v
				} else {
					resp = "(nil)"
				}
			} else {
				resp = "ERR wrong number of args"
			}
		case "DEL":
			if len(args) >= 1 {
				n := store.Del(args...)
				resp = fmt.Sprintf("%d", n)
			} else {
				resp = "ERR wrong number of args"
			}
		default:
			resp = "ERR unknown command"
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"response": resp})
	})

	log.Println("HTTP Mini Redis bridge running on http://localhost:9090")
	log.Fatal(http.ListenAndServe(":9090", nil))
}
