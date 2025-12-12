package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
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

// Simple line-based AOF persistence
type AOF struct {
	mu  sync.Mutex
	f   *os.File
	buf *bufio.Writer
}

func NewAOF(filename string) *AOF {
	f, err := os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		log.Fatalf("AOF open: %v", err)
	}
	return &AOF{f: f, buf: bufio.NewWriter(f)}
}

func (a *AOF) Append(cmd []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, s := range cmd {
		cmd[i] = strings.ReplaceAll(strings.ReplaceAll(s, "\t", "\\t"), "\n", "\\n")
	}
	line := strings.Join(cmd, "\t") + "\n"
	a.buf.WriteString(line)
	a.buf.Flush()
	a.f.Sync()
}

func (a *AOF) Load(store *Store) {
	scanner := bufio.NewScanner(a.f)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, "\t")
		for i, s := range parts {
			parts[i] = strings.ReplaceAll(strings.ReplaceAll(s, "\\t", "\t"), "\\n", "\n")
		}
		if len(parts) == 0 {
			continue
		}
		switch strings.ToUpper(parts[0]) {
		case "SET":
			if len(parts) >= 3 {
				store.Set(parts[1], parts[2])
			}
		case "HSET":
			if len(parts) >= 4 {
				store.HSet(parts[1], parts[2], parts[3])
			}
		case "DEL":
			if len(parts) >= 2 {
				store.Del(parts[1:]...)
			}
		}
	}
}

func main() {
	store := NewStore()
	aof := NewAOF("appendonly.aof")
	aof.Load(store)

	ln, err := net.Listen("tcp", "127.0.0.1:6379")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	log.Println("Mini Redis listening on 127.0.0.1:6379")

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			continue
		}
		go handleConn(conn, store, aof)
	}
}

func handleConn(conn net.Conn, store *Store, aof *AOF) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		cmd := strings.ToUpper(parts[0])

		switch cmd {
		case "PING":
			writeLine(w, "PONG")
		case "ECHO":
			if len(parts) >= 2 {
				writeLine(w, parts[1])
			} else {
				writeLine(w, "")
			}
		case "SET":
			if len(parts) < 3 {
				writeLine(w, "ERR wrong number of args")
				continue
			}
			store.Set(parts[1], parts[2])
			aof.Append(parts)
			writeLine(w, "OK")
		case "GET":
			if len(parts) < 2 {
				writeLine(w, "ERR wrong number of args")
				continue
			}
			if v, ok := store.Get(parts[1]); ok {
				writeLine(w, v)
			} else {
				writeLine(w, "(nil)")
			}
		case "HSET":
			if len(parts) < 4 {
				writeLine(w, "ERR wrong number of args")
				continue
			}
			store.HSet(parts[1], parts[2], parts[3])
			aof.Append(parts)
			writeLine(w, "1")
		case "HGET":
			if len(parts) < 3 {
				writeLine(w, "ERR wrong number of args")
				continue
			}
			if v, ok := store.HGet(parts[1], parts[2]); ok {
				writeLine(w, v)
			} else {
				writeLine(w, "(nil)")
			}
		case "DEL":
			if len(parts) < 2 {
				writeLine(w, "ERR wrong number of args")
				continue
			}
			n := store.Del(parts[1:]...)
			aof.Append(parts)
			writeLine(w, fmt.Sprintf("%d", n))
		case "QUIT":
			return
		default:
			writeLine(w, "ERR unknown command")
		}
	}
}

func writeLine(w *bufio.Writer, msg string) {
	w.WriteString(msg + "\n")
	w.Flush()
}
