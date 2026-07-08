package languages

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

func TestTSExtractor_NestJsModuleSkipsNonUseClass(t *testing.T) {
	// useValue / bare-class providers must not produce useClass edges —
	// those are the @Inject(TOKEN) feature's territory, handled separately.
	src := []byte(`
import { Module } from '@nestjs/common';

@Module({
  providers: [
    { provide: 'TOKEN', useValue: 42 },
    BareService,
  ],
})
export class M {}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("m.ts", src)
	require.NoError(t, err)

	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeProvides) {
		if ed.Meta == nil {
			continue
		}
		if b, _ := ed.Meta["binding"].(string); b == "useClass" {
			t.Fatalf("unexpected useClass edge: %+v", ed)
		}
	}
}

func TestTSExtractor_NestJsInjectConsumer(t *testing.T) {
	// @Inject(TOKEN) in a constructor param emits an EdgeConsumes from
	// the declaring class to the token, tagged via:"@Inject". Edge is
	// unresolved::<tok> — the resolver walks the graph to find the
	// matching `export const` node.
	src := []byte(`
import { Inject, Injectable } from '@nestjs/common';
import { DB_URL } from './tokens';

@Injectable()
export class ConfigService {
  constructor(@Inject(DB_URL) private readonly dbUrl: string) {}
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("config.service.ts", src)
	require.NoError(t, err)

	var consume *basetypes.Edge
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeConsumes) {
		if ed.Meta == nil {
			continue
		}
		if v, _ := ed.Meta["via"].(string); v == "@Inject" {
			consume = ed
			break
		}
	}
	require.NotNil(t, consume, "expected EdgeConsumes from @Inject")
	assert.Equal(t, "config.service.ts::ConfigService", consume.From)
	assert.Equal(t, "unresolved::DB_URL", consume.To)
	assert.Equal(t, "DB_URL", consume.Meta["di_token"])
}

func TestTSExtractor_NestJsUseValueProvider(t *testing.T) {
	// Non-useClass providers (useValue, useFactory, useExisting) emit
	// an EdgeProvides from the module to the token itself, so
	// find_usages on the token surfaces the module as a provider.
	src := []byte(`
import { Module } from '@nestjs/common';
import { DB_URL } from './tokens';

@Module({
  providers: [
    { provide: DB_URL, useValue: 'postgres://localhost' },
  ],
})
export class ConfigModule {}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("config.module.ts", src)
	require.NoError(t, err)

	var provide *basetypes.Edge
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeProvides) {
		if ed.Meta == nil {
			continue
		}
		if b, _ := ed.Meta["binding"].(string); b == "useValue" {
			provide = ed
			break
		}
	}
	require.NotNil(t, provide, "expected a useValue EdgeProvides")
	assert.Equal(t, "config.module.ts::ConfigModule", provide.From)
	assert.Equal(t, "unresolved::DB_URL", provide.To)
	assert.Equal(t, "DB_URL", provide.Meta["di_token"])
}

func TestTSExtractor_NestJsStringLiteralToken(t *testing.T) {
	// `{ provide: 'X', useValue: ... }` — string-literal token form
	// should be treated identically to the identifier form.
	src := []byte(`
import { Module } from '@nestjs/common';

@Module({
  providers: [
    { provide: 'CACHE_TTL', useValue: 300 },
  ],
})
export class M {}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("m.ts", src)
	require.NoError(t, err)

	var seen bool
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeProvides) {
		if ed.Meta == nil {
			continue
		}
		if tok, _ := ed.Meta["di_token"].(string); tok == "CACHE_TTL" {
			seen = true
			break
		}
	}
	assert.True(t, seen, "string-literal token should produce a binding edge")
}

func TestTSExtractor_NestJsFieldInject(t *testing.T) {
	// Field-level @Inject: decorators are CHILDREN of public_field_definition
	// in tree-sitter-typescript (unlike method decorators which are siblings).
	// Both explicit-token and implicit (paren-only) forms should work.
	src := []byte(`
import { Inject, Injectable } from '@nestjs/common';

@Injectable()
export class AuditService {
  @Inject('DB_URL')
  private readonly dbUrl!: string;

  @Inject(LOGGER)
  private readonly log!: Logger;
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("audit.ts", src)
	require.NoError(t, err)

	var tokens []string
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeConsumes) {
		if ed.Meta == nil {
			continue
		}
		if v, _ := ed.Meta["via"].(string); v == "@Inject" {
			tokens = append(tokens, ed.Meta["di_token"].(string))
		}
	}
	assert.Contains(t, tokens, "DB_URL")
	assert.Contains(t, tokens, "LOGGER")
}

func TestTSExtractor_NestJsFieldInject_ImplicitToken(t *testing.T) {
	// `@Inject()` with no argument — currently a no-op because the implicit
	// form needs the field's type annotation to be the token, and we don't
	// wire that path yet. Documented here so the behaviour is explicit and
	// a future change that adds implicit-token support has a test to flip.
	src := []byte(`
import { Inject } from '@nestjs/common';

export class X {
  @Inject()
  private readonly foo!: Foo;
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("x.ts", src)
	require.NoError(t, err)

	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeConsumes) {
		if ed.Meta != nil {
			if v, _ := ed.Meta["via"].(string); v == "@Inject" {
				t.Fatalf("unexpected edge from implicit @Inject(): %+v", ed)
			}
		}
	}
}

func TestTSExtractor_NestJsDynamicModule(t *testing.T) {
	// static forRoot(...) returns a DynamicModule whose providers array
	// must be extracted identically to a @Module({ providers: [...] }).
	// origin meta surfaces the method name so agents can tell the
	// binding came from a dynamic module, not a decorator.
	src := []byte(`
import { DynamicModule, Module } from '@nestjs/common';
import { CACHE_TTL } from './tokens';

@Module({})
export class CacheModule {
  static forRoot(ttl: number): DynamicModule {
    return {
      module: CacheModule,
      providers: [
        { provide: CACHE_TTL, useValue: ttl },
      ],
      exports: [],
    };
  }
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("cache.module.ts", src)
	require.NoError(t, err)

	var found *basetypes.Edge
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeProvides) {
		if ed.Meta == nil {
			continue
		}
		if origin, _ := ed.Meta["origin"].(string); origin == "forRoot" {
			found = ed
			break
		}
	}
	require.NotNil(t, found, "expected a forRoot-origin Provides edge")
	assert.Equal(t, "CACHE_TTL", found.Meta["di_token"])
	assert.Equal(t, "useValue", found.Meta["binding"])
}

func TestTSExtractor_NestJsDynamicModule_IgnoresInstanceMethod(t *testing.T) {
	// Non-static forRoot (unlikely but possible in pathological code)
	// must not be treated as a dynamic-module factory — NestJS only
	// calls these at module registration, where they have to be static.
	src := []byte(`
import { Module } from '@nestjs/common';

@Module({})
export class X {
  forRoot() {
    return {
      providers: [{ provide: 'SHOULDNT_EMIT', useValue: 1 }],
    };
  }
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("x.ts", src)
	require.NoError(t, err)
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeProvides) {
		if ed.Meta != nil {
			if tok, _ := ed.Meta["di_token"].(string); tok == "SHOULDNT_EMIT" {
				t.Fatal("instance forRoot should not produce bindings")
			}
		}
	}
}

func TestTSExtractor_AngularInjectFunction(t *testing.T) {
	// Angular's `inject()` function-style DI inside a class field
	// initializer should type `this.<field>` as the target class so
	// the resolver can route method calls correctly.
	src := []byte(`
import { Injectable, inject } from '@angular/core';
import { UsersService } from './users.service';

@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly users = inject(UsersService);
  findUser(id: string) {
    return this.users.findOne(id);
  }
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("auth.service.ts", src)
	require.NoError(t, err)

	// The findOne call should carry receiver_type=UsersService on its
	// edge Meta, which the resolver uses to pick UsersService.findOne
	// even if other classes in the repo define a findOne too.
	var call *basetypes.Edge
	for _, ed := range edgesOfKind(result.Edges, basetypes.EdgeCalls) {
		if ed.Meta != nil {
			if rt, _ := ed.Meta["receiver_type"].(string); rt == "UsersService" {
				call = ed
				break
			}
		}
	}
	require.NotNil(t, call, "expected a call with receiver_type=UsersService")
}

func TestTSExtractor_AngularInjectOnlyIdentifierArg(t *testing.T) {
	// `inject()` with a non-identifier argument (e.g. `inject(TOKEN)` where
	// TOKEN is imported as a non-class value) should still be accepted —
	// our extractor only gates on the argument being an identifier, not
	// on its being a class. A non-identifier argument yields no type.
	src := []byte(`
import { inject } from '@angular/core';

export class X {
  private thing = inject(something.else);
  foo() { return this.thing; }
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("x.ts", src)
	require.NoError(t, err)
	// Should not panic; no assertion needed beyond parse cleanliness.
	_ = result
}

func TestTSExtractor_DocAndVisibility(t *testing.T) {
	src := []byte(`/**
 * Greets the world.
 */
export function hello() {}

/** internal helper. */
function helper() {}

/**
 * Server class.
 *
 * @remarks fancy.
 */
export class Server {
  private secret = "x";

  /** start it up. */
  public start() {}
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("server.ts", src)
	require.NoError(t, err)

	byID := map[string]*basetypes.Node{}
	for _, n := range result.Nodes {
		byID[n.ID] = n
	}

	hello := byID["server.ts::hello"]
	require.NotNil(t, hello)
	if hello.Meta["doc"] != "Greets the world." {
		t.Fatalf("hello.doc = %q", hello.Meta["doc"])
	}
	if hello.Meta["visibility"] != "public" {
		t.Fatalf("hello.visibility = %q", hello.Meta["visibility"])
	}

	helper := byID["server.ts::helper"]
	require.NotNil(t, helper)
	if helper.Meta["visibility"] != "private" {
		t.Fatalf("helper.visibility = %q", helper.Meta["visibility"])
	}
	if helper.Meta["doc"] != "internal helper." {
		t.Fatalf("helper.doc = %q", helper.Meta["doc"])
	}

	server := byID["server.ts::Server"]
	require.NotNil(t, server)
	if server.Meta["visibility"] != "public" {
		t.Fatalf("Server.visibility = %q", server.Meta["visibility"])
	}
	if server.Meta["doc"] != "Server class." {
		t.Fatalf("Server.doc = %q", server.Meta["doc"])
	}

	start := byID["server.ts::Server.start"]
	require.NotNil(t, start)
	if start.Meta["visibility"] != "public" {
		t.Fatalf("Server.start.visibility = %q", start.Meta["visibility"])
	}
	if start.Meta["doc"] != "start it up." {
		t.Fatalf("Server.start.doc = %q", start.Meta["doc"])
	}

	secret := byID["server.ts::Server.secret"]
	require.NotNil(t, secret)
	if secret.Meta["visibility"] != "private" {
		t.Fatalf("Server.secret.visibility = %q", secret.Meta["visibility"])
	}
}

func TestTSExtractor_AnnotationEdges(t *testing.T) {
	src := []byte(`@Controller("/users")
export class UsersController {
  @Get("/:id")
  @UseGuards(AuthGuard)
  findOne() {}

  @Inject(USER_TOKEN)
  private userService: UserService;
}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("users.ts", src)
	require.NoError(t, err)

	// Annotation nodes deduped per name.
	annNodes := map[string]*basetypes.Node{}
	for _, n := range result.Nodes {
		if v, _ := n.Meta["kind"].(string); v == "annotation" {
			annNodes[n.ID] = n
		}
	}
	for _, want := range []string{"Controller", "Get", "UseGuards", "Inject"} {
		id := "annotation::typescript::" + want
		if _, ok := annNodes[id]; !ok {
			t.Fatalf("missing annotation node %s", id)
		}
	}

	// Edges from concrete symbols to annotation nodes.
	edges := map[string][]string{}
	argsByEdge := map[string]string{}
	for _, e := range result.Edges {
		if e.Kind != basetypes.EdgeAnnotated {
			continue
		}
		edges[e.From] = append(edges[e.From], e.To)
		if v, ok := e.Meta["args"].(string); ok {
			argsByEdge[e.From+"->"+e.To] = v
		}
	}

	classFromID := "users.ts::UsersController"
	if !contains(edges[classFromID], "annotation::typescript::Controller") {
		t.Fatalf("missing Controller edge from class, got %v", edges[classFromID])
	}
	if argsByEdge[classFromID+"->annotation::typescript::Controller"] != `"/users"` {
		t.Fatalf("Controller args = %q", argsByEdge[classFromID+"->annotation::typescript::Controller"])
	}

	methodID := "users.ts::UsersController.findOne"
	if !contains(edges[methodID], "annotation::typescript::Get") {
		t.Fatalf("missing @Get on findOne, got %v", edges[methodID])
	}
	if !contains(edges[methodID], "annotation::typescript::UseGuards") {
		t.Fatalf("missing @UseGuards on findOne, got %v", edges[methodID])
	}

	fieldID := "users.ts::UsersController.userService"
	if !contains(edges[fieldID], "annotation::typescript::Inject") {
		t.Fatalf("missing @Inject on field, got %v", edges[fieldID])
	}
}

func contains(haystack []string, needle string) bool {
	for _, h := range haystack {
		if h == needle {
			return true
		}
	}
	return false
}

func TestTSExtractor_GenericTypeParams(t *testing.T) {
	src := []byte(`export function map<T, R extends string>(in: T[], f: (t: T) => R): R[] {
  return in.map(f);
}

export class Cache<K extends string, V = unknown> {}
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("u.ts", src)
	require.NoError(t, err)

	byID := map[string]*basetypes.Node{}
	for _, n := range result.Nodes {
		byID[n.ID] = n
	}

	mapFn := byID["u.ts::map"]
	require.NotNil(t, mapFn)
	tp, _ := mapFn.Meta["type_params"].([]map[string]string)
	require.Len(t, tp, 2)
	assert.Equal(t, "T", tp[0]["name"])
	assert.Equal(t, "R", tp[1]["name"])
	assert.Equal(t, "string", tp[1]["bound"])

	cache := byID["u.ts::Cache"]
	require.NotNil(t, cache)
	tp2, _ := cache.Meta["type_params"].([]map[string]string)
	require.Len(t, tp2, 2)
	assert.Equal(t, "K", tp2[0]["name"])
	assert.Equal(t, "string", tp2[0]["bound"])
	assert.Equal(t, "V", tp2[1]["name"])
	assert.Equal(t, "unknown", tp2[1]["default"])
}

func TestTSExtractor_ImportNodes(t *testing.T) {
	src := []byte(`import { Component } from "@nestjs/common";
import * as fs from "fs";
import { foo } from "./local";
`)
	e := NewTypeScriptExtractor()
	result, err := e.Extract("a.ts", src)
	require.NoError(t, err)

	imports := nodesOfKind(result.Nodes, basetypes.KindImport)
	require.GreaterOrEqual(t, len(imports), 3)

	byID := map[string]*basetypes.Node{}
	for _, n := range imports {
		byID[n.ID] = n
	}

	nest := byID[`a.ts::import::@nestjs/common`]
	require.NotNil(t, nest)
	assert.Equal(t, true, nest.Meta["is_external"])

	local := byID[`a.ts::import::./local`]
	require.NotNil(t, local)
	assert.Equal(t, false, local.Meta["is_external"])
}

// TestInterfaceMemberTypeReferences is part of the C10 set: a TS interface
// references the types used by its property and method-return members.
func TestInterfaceMemberTypeReferences(t *testing.T) {
	src := []byte("interface Svc {\n  repo: Repository;\n  find(id: string): User;\n}\n")
	res, err := NewTypeScriptExtractor().Extract("m.ts", src)
	require.NoError(t, err)
	refs := map[string]string{}
	for _, e := range res.Edges {
		if e.Kind == basetypes.EdgeReferences && e.From == "m.ts::Svc" {
			ctx, _ := e.Meta["ref_context"].(string)
			refs[e.To] = ctx
		}
	}
	assert.Equal(t, "field", refs["unresolved::Repository"], "property type ref")
	assert.Equal(t, "return_type", refs["unresolved::User"], "method return type ref")
}

// TestInstantiateNewExpression is part of the C10 set: `new Foo()` produces a
// typed instantiation edge attributed to the enclosing function.
func TestInstantiateNewExpression(t *testing.T) {
	src := []byte("class Foo {}\nfunction make() {\n  const a = new Foo();\n  return a;\n}\n")
	res, err := NewTypeScriptExtractor().Extract("m.ts", src)
	require.NoError(t, err)
	var sawInst bool
	for _, e := range res.Edges {
		if e.Kind == basetypes.EdgeInstantiates && e.From == "m.ts::make" && e.To == "unresolved::Foo" {
			sawInst = true
		}
	}
	assert.True(t, sawInst, "new Foo() should emit an instantiation edge from make")
}

// TestTemplateExprCallMining is part of the C10 set: a call inside a template
// substitution is mined as a call, a tagged-template tag is a call (not a
// function-as-value), and both are attributed to the enclosing function.
func TestTemplateExprCallMining(t *testing.T) {
	src := []byte("function tag(s){return s}\nfunction y(x){return x}\n" +
		"function f() {\n  const a = `${y(1)} done`;\n  const b = tag`x ${y(2)}`;\n}\n")
	res, err := NewTypeScriptExtractor().Extract("m.ts", src)
	require.NoError(t, err)
	var callY, callTag, fnvalTag bool
	for _, e := range res.Edges {
		if e.Kind == basetypes.EdgeCalls && e.From == "m.ts::f" && e.To == "unresolved::y" {
			callY = true
		}
		if e.Kind == basetypes.EdgeCalls && e.From == "m.ts::f" && e.To == "unresolved::tag" {
			callTag = true
		}
		if e.Meta != nil {
			if v, _ := e.Meta["via"].(string); v == "callback_candidate" {
				if nm, _ := e.Meta["fn_value_name"].(string); nm == "tag" {
					fnvalTag = true
				}
			}
		}
	}
	assert.True(t, callY, "a call inside a template substitution is mined")
	assert.True(t, callTag, "a tagged-template tag is a call")
	assert.False(t, fnvalTag, "a tagged-template tag is NOT a function-as-value candidate")
}
