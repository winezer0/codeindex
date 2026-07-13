package trpc_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/trpc"
)

// TestTRPC_Provider 验证 createTRPCRouter 提供方检测。
func TestTRPC_Provider(t *testing.T) {
	src := []byte(`import { initTRIP } from "@trpc/server";
import { z } from "zod";

const t = initTRIP.create();
const publicProcedure = t.procedure;

const appRouter = t.router({
  user: {
    list: publicProcedure.query(async () => {
      return [];
    }),
    get: publicProcedure.input(z.object({ id: z.string() })).query(async ({ input }) => {
      return { id: input.id };
    }),
    create: publicProcedure.input(z.object({ name: z.string() })).mutation(async ({ input }) => {
      return { name: input.name };
    }),
  },
});

export type AppRouter = typeof appRouter;
`)
	ext := &trpc.TRPCExtractor{}
	got := ext.Extract("app-router.ts", src, store)

	if len(got) < 1 {
		t.Fatalf("expected at least 1 contract, got %d; details: %+v", len(got), got)
	}

	found := map[string]bool{}
	for _, c := range got {
		if c.Role != contracts2.RoleProvider {
			continue
		}
		proc, _ := c.Meta["procedure"].(string)
		procType, _ := c.Meta["type"].(string)
		found[proc+"#"+procType] = true
	}

	for _, key := range []string{"list#query", "get#query", "create#mutation"} {
		if !found[key] {
			t.Errorf("expected provider contract %q not found; got: %+v", key, got)
		}
	}
}

// TestTRPC_Consumer 验证 trpc.X.Y.useZ() 客户端调用检测。
func TestTRPC_Consumer(t *testing.T) {
	src := []byte(`import { trpc } from "../utils/trpc";

function UserList() {
  const { data } = trpc.user.list.useQuery();
  return data;
}

function UserGet() {
  const { data } = trpc.user.get.useQuery({ id: "123" });
  return data;
}

function UserCreate() {
  const mutation = trpc.user.create.useMutation();
  return mutation;
}
`)
	ext := &trpc.TRPCExtractor{}
	got := ext.Extract("page.tsx", src, store)

	if len(got) < 1 {
		t.Fatalf("expected at least 1 contract, got %d; details: %+v", len(got), got)
	}

	type call struct {
		router, proc, procType string
	}
	expected := []call{
		{"user", "list", "query"},
		{"user", "get", "query"},
		{"user", "create", "mutation"},
	}

	for _, exp := range expected {
		matched := false
		for _, c := range got {
			if c.Role != contracts2.RoleConsumer {
				continue
			}
			r, _ := c.Meta["router"].(string)
			p, _ := c.Meta["procedure"].(string)
			pt, _ := c.Meta["type"].(string)
			if r == exp.router && p == exp.proc && pt == exp.procType {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("expected consumer contract %s.%s (%s) not found; got: %+v",
				exp.router, exp.proc, exp.procType, got)
		}
	}
}

// TestTRPC_Mixed 验证混合场景下同时检测提供方和消费方。
func TestTRPC_Mixed(t *testing.T) {
	src := []byte(`import { initTRIP } from "@trpc/server";
import { trpc } from "../utils/trpc";

const t = initTRIP.create();
const publicProcedure = t.procedure;

const postRouter = t.router({
  post: {
    list: publicProcedure.query(async () => []),
    create: publicProcedure.input(z.object({ title: z.string() })).mutation(async ({ input }) => {
      return { title: input.title };
    }),
  },
});

function PostList() {
  const { data } = trpc.post.list.useQuery();
  return data;
}
`)
	ext := &trpc.TRPCExtractor{}
	got := ext.Extract("post-router.ts", src, store)

	if len(got) < 3 {
		t.Fatalf("expected at least 3 contracts, got %d; details: %+v", len(got), got)
	}

	providerCount := 0
	consumerCount := 0
	for _, c := range got {
		framework, _ := c.Meta["framework"].(string)
		if framework != "trpc" {
			t.Errorf("expected framework 'trpc', got %q", framework)
		}
		switch c.Role {
		case contracts2.RoleProvider:
			providerCount++
		case contracts2.RoleConsumer:
			consumerCount++
		}
	}

	if providerCount < 2 {
		t.Errorf("expected at least 2 providers, got %d", providerCount)
	}
	if consumerCount < 1 {
		t.Errorf("expected at least 1 consumer, got %d", consumerCount)
	}
}



// TestTRPC_SupportedLanguages 验证支持的语言列表。
func TestTRPC_SupportedLanguages(t *testing.T) {
	ext := &trpc.TRPCExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) < 2 {
		t.Fatalf("expected at least 2 languages, got %d", len(langs))
	}

	hasTS, hasJS := false, false
	for _, l := range langs {
		if l == "typescript" {
			hasTS = true
		}
		if l == "javascript" {
			hasJS = true
		}
	}
	if !hasTS || !hasJS {
		t.Errorf("expected typescript and javascript in languages, got %v", langs)
	}
}

// TestTRPC_NoMatch 验证无 tRPC 代码时不产生契约。
func TestTRPC_NoMatch(t *testing.T) {
	src := []byte(`function hello() {
  return "world";
}
`)
	ext := &trpc.TRPCExtractor{}
	got := ext.Extract("plain.ts", src, store)

	if len(got) != 0 {
		t.Errorf("expected 0 contracts for non-trpc file, got %d; details: %+v", len(got), got)
	}
}

var store = memstore.NewMemoryStore(nil, nil)
