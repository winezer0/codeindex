package httpclient_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/httpclient"
)

func TestClientExtractor_SupportedLanguages(t *testing.T) {
	ext := &httpclient.ClientExtractor{}
	langs := ext.SupportedLanguages()
	want := map[string]bool{"python": true, "ruby": true, "php": true, "java": true, "kotlin": true, "rust": true}
	if len(langs) != len(want) {
		t.Fatalf("expected %d languages, got %d: %v", len(want), len(langs), langs)
	}
	for _, l := range langs {
		if !want[l] {
			t.Errorf("unexpected language: %s", l)
		}
	}
}

func TestClientExtractor_PythonRequests(t *testing.T) {
	src := []byte(`import requests
import httpx

def fetch_users():
    resp = requests.get("http://api.example.com/users")
    resp2 = requests.post("http://api.example.com/users", json=data)
    resp3 = httpx.get("http://api.example.com/users")
    resp4 = urllib.request.urlopen("http://api.example.com/health")
`)
	ext := &httpclient.ClientExtractor{}
	got := ext.Extract("client.py", src, store)

	if len(got) < 4 {
		t.Fatalf("expected at least 4 contracts, got %d; details: %+v", len(got), got)
	}

	methods := map[string]string{}
	frameworks := map[string]string{}
	for _, c := range got {
		if c.Role != contracts2.RoleConsumer {
			t.Errorf("role = %v, want consumer", c.Role)
		}
		if c.Confidence != 0.85 {
			t.Errorf("confidence = %v, want 0.85", c.Confidence)
		}
		method, _ := c.Meta["method"].(string)
		path, _ := c.Meta["path"].(string)
		framework, _ := c.Meta["framework"].(string)
		methods[method+" "+path] = path
		frameworks[method+" "+path] = framework
	}

	checks := []struct {
		key      string
		wantPath string
		wantFW   string
	}{
		{"GET http://api.example.com/users", "http://api.example.com/users", "requests"},
		{"POST http://api.example.com/users", "http://api.example.com/users", "requests"},
		{"GET http://api.example.com/users", "http://api.example.com/users", "requests"},
		{"GET http://api.example.com/health", "http://api.example.com/health", "urllib"},
	}

	seen := 0
	for _, chk := range checks {
		if p, ok := methods[chk.key]; ok {
			if p != chk.wantPath {
				t.Errorf("%s: path = %v, want %v", chk.key, p, chk.wantPath)
			}
			if f, ok := frameworks[chk.key]; ok && f != chk.wantFW {
				t.Errorf("%s: framework = %v, want %v", chk.key, f, chk.wantFW)
			}
			seen++
		}
	}
	if seen < 3 {
		t.Errorf("only matched %d of %d expected patterns; methods=%v", seen, len(checks), methods)
	}
}

func TestClientExtractor_RubyHTTParty(t *testing.T) {
	src := []byte(`require 'net/http'
require 'httparty'
require 'faraday'
require 'rest-client'

response = Net::HTTP.get(URI("http://api.example.com/users"))
response2 = HTTParty.get("http://api.example.com/users")
response3 = Faraday.get("http://api.example.com/users")
response4 = RestClient.get("http://api.example.com/users")
`)
	ext := &httpclient.ClientExtractor{}
	got := ext.Extract("client.rb", src, store)

	if len(got) < 4 {
		t.Fatalf("expected at least 4 contracts, got %d; details: %+v", len(got), got)
	}

	frameworkSet := map[string]int{}
	for _, c := range got {
		if c.Role != contracts2.RoleConsumer {
			t.Errorf("role = %v, want consumer", c.Role)
		}
		fw, _ := c.Meta["framework"].(string)
		frameworkSet[fw]++
	}

	expectFW := []string{"Net::HTTP", "HTTParty/Faraday/RestClient"}
	for _, fw := range expectFW {
		if frameworkSet[fw] == 0 {
			t.Errorf("missing framework: %s; got %v", fw, frameworkSet)
		}
	}

	for _, c := range got {
		path, _ := c.Meta["path"].(string)
		if path != "http://api.example.com/users" {
			t.Errorf("unexpected path: %v", path)
		}
	}
}

func TestClientExtractor_PHPGuzzle(t *testing.T) {
	src := []byte(`<?php
$users = $guzzle->get("/api/users");
$newUser = $guzzle->post("/api/users", ['json' => $data]);
$content = file_get_contents("http://api.example.com/health");
`)
	ext := &httpclient.ClientExtractor{}
	got := ext.Extract("client.php", src, store)

	if len(got) < 3 {
		t.Fatalf("expected at least 3 contracts, got %d; details: %+v", len(got), got)
	}

	found := map[string]bool{}
	for _, c := range got {
		if c.Role != contracts2.RoleConsumer {
			t.Errorf("role = %v, want consumer", c.Role)
		}
		method, _ := c.Meta["method"].(string)
		path, _ := c.Meta["path"].(string)
		found[method+" "+path] = true
	}

	checks := []string{"GET /api/users", "POST /api/users", "GET http://api.example.com/health"}
	for _, chk := range checks {
		if !found[chk] {
			t.Errorf("missing contract: %s; got %v", chk, found)
		}
	}
}

func TestClientExtractor_JavaHttpClient(t *testing.T) {
	src := []byte(`import org.springframework.web.client.RestTemplate;
import org.springframework.web.reactive.function.client.WebClient;

public class ApiClient {
    private final RestTemplate restTemplate = new RestTemplate();
    private final WebClient webClient = WebClient.create();

    public User getUser() {
        return restTemplate.getForObject("/api/users", User.class);
    }

    public User createUser() {
        return webClient.get().uri("/api/users").retrieve().bodyToMono(User.class).block();
    }
}
`)
	ext := &httpclient.ClientExtractor{}
	got := ext.Extract("ApiClient.java", src, store)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}

	found := map[string]bool{}
	for _, c := range got {
		if c.Role != contracts2.RoleConsumer {
			t.Errorf("role = %v, want consumer", c.Role)
		}
		method, _ := c.Meta["method"].(string)
		path, _ := c.Meta["path"].(string)
		found[method+" "+path] = true
	}

	checks := []string{"GET /api/users"}
	for _, chk := range checks {
		if !found[chk] {
			t.Errorf("missing contract: %s; got %v", chk, found)
		}
	}

	for _, c := range got {
		if c.Confidence != 0.85 {
			t.Errorf("confidence = %v, want 0.85", c.Confidence)
		}
	}
}

func TestClientExtractor_RustReqwest(t *testing.T) {
	src := []byte(`use reqwest;

async fn fetch_users() {
    let resp = reqwest::get("http://api.example.com/users").await;
    let resp2 = reqwest::Client::new().get("http://api.example.com/users").send().await;
}
`)
	ext := &httpclient.ClientExtractor{}
	got := ext.Extract("client.rs", src, store)

	if len(got) < 2 {
		t.Fatalf("expected at least 2 contracts, got %d; details: %+v", len(got), got)
	}

	for _, c := range got {
		if c.Role != contracts2.RoleConsumer {
			t.Errorf("role = %v, want consumer", c.Role)
		}
		fw, _ := c.Meta["framework"].(string)
		if fw != "reqwest" {
			t.Errorf("framework = %v, want reqwest", fw)
		}
		method, _ := c.Meta["method"].(string)
		if method != "GET" {
			t.Errorf("method = %v, want GET", method)
		}
		path, _ := c.Meta["path"].(string)
		if path != "http://api.example.com/users" {
			t.Errorf("path = %v, want http://api.example.com/users", path)
		}
	}
}

func TestClientExtractor_NoMatch(t *testing.T) {
	src := []byte(`package main
func hello() string {
	return "hello world"
}
`)
	ext := &httpclient.ClientExtractor{}
	got := ext.Extract("main.go", src, store)

	if len(got) != 0 {
		t.Fatalf("expected 0 contracts for non-matching file, got %d", len(got))
	}
}

func TestClientExtractor_InterfaceAssertion(t *testing.T) {
	var _ contracts2.Extractor = (*httpclient.ClientExtractor)(nil)
}

var store = memstore.NewMemoryStore(nil, nil)
