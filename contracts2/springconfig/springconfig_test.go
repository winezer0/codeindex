package springconfig_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/codeindex/contracts2/springconfig"
)

// TestSpringConfig_KeyValue 验证 @Value("${key:default}") 注解解析。
func TestSpringConfig_KeyValue(t *testing.T) {
	src := []byte(`package com.example;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

@Component
public class AppConfig {
    @Value("${app.name}")
    private String appName;

    @Value("${database.url:jdbc:mysql://localhost}")
    private String dbUrl;
}
`)
	ext := &springconfig.SpringConfigExtractor{}
	got := ext.Extract("AppConfig.java", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	appName := got[0]
	if appName.Type != contracts2.ContractEnv {
		t.Errorf("expected type ContractEnv, got %s", appName.Type)
	}
	if appName.Role != contracts2.RoleConsumer {
		t.Errorf("expected role Consumer, got %s", appName.Role)
	}
	key, ok := appName.Meta["key"].(string)
	if !ok || key != "app.name" {
		t.Errorf("expected key 'app.name', got '%v'", appName.Meta["key"])
	}
	if appName.Meta["default"] != "" {
		t.Errorf("expected empty default, got '%v'", appName.Meta["default"])
	}
	if appName.Meta["framework"] != "spring" {
		t.Errorf("expected framework 'spring', got '%v'", appName.Meta["framework"])
	}
	if appName.Confidence != 0.9 {
		t.Errorf("expected confidence 0.9, got %f", appName.Confidence)
	}

	dbUrl := got[1]
	key2, ok := dbUrl.Meta["key"].(string)
	if !ok || key2 != "database.url" {
		t.Errorf("expected key 'database.url', got '%v'", dbUrl.Meta["key"])
	}
	if dbUrl.Meta["default"] != "jdbc:mysql://localhost" {
		t.Errorf("expected default 'jdbc:mysql://localhost', got '%v'", dbUrl.Meta["default"])
	}
}

// TestSpringConfig_Spel 验证 @Value("#{...}") SpEL 表达式解析。
func TestSpringConfig_Spel(t *testing.T) {
	src := []byte(`package com.example;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

@Component
public class SpelConfig {
    @Value("#{systemProperties['user.region']}")
    private String region;

    @Value("#{someBean.property}")
    private String beanProp;
}
`)
	ext := &springconfig.SpringConfigExtractor{}
	got := ext.Extract("SpelConfig.java", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	region := got[0]
	key, ok := region.Meta["key"].(string)
	if !ok || key != "systemProperties['user.region']" {
		t.Errorf("expected key \"systemProperties['user.region']\", got '%v'", region.Meta["key"])
	}
	if region.Meta["pattern"] != "spel" {
		t.Errorf("expected pattern 'spel', got '%v'", region.Meta["pattern"])
	}
	if region.Meta["framework"] != "spring" {
		t.Errorf("expected framework 'spring', got '%v'", region.Meta["framework"])
	}
	if region.Confidence != 0.9 {
		t.Errorf("expected confidence 0.9, got %f", region.Confidence)
	}

	beanProp := got[1]
	key2, ok := beanProp.Meta["key"].(string)
	if !ok || key2 != "someBean.property" {
		t.Errorf("expected key 'someBean.property', got '%v'", beanProp.Meta["key"])
	}
}

// TestSpringConfig_ConfigProps 验证 @ConfigurationProperties(prefix = "...") 解析。
func TestSpringConfig_ConfigProps(t *testing.T) {
	src := []byte(`package com.example;
import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "app")
public class AppProperties {
    private String name;
    private String version;
}

@ConfigurationProperties(prefix = "database.config")
public class DbProperties {
    private String url;
}
`)
	ext := &springconfig.SpringConfigExtractor{}
	got := ext.Extract("AppProperties.java", src, store)

	if len(got) != 2 {
		t.Fatalf("expected 2 contracts, got %d; details: %+v", len(got), got)
	}

	app := got[0]
	key, ok := app.Meta["key"].(string)
	if !ok || key != "app" {
		t.Errorf("expected key 'app', got '%v'", app.Meta["key"])
	}
	if app.Meta["pattern"] != "config_properties" {
		t.Errorf("expected pattern 'config_properties', got '%v'", app.Meta["pattern"])
	}
	if app.Meta["framework"] != "spring" {
		t.Errorf("expected framework 'spring', got '%v'", app.Meta["framework"])
	}
	if app.Type != contracts2.ContractEnv {
		t.Errorf("expected type ContractEnv, got %s", app.Type)
	}
	if app.Confidence != 0.9 {
		t.Errorf("expected confidence 0.9, got %f", app.Confidence)
	}

	db := got[1]
	key2, ok := db.Meta["key"].(string)
	if !ok || key2 != "database.config" {
		t.Errorf("expected key 'database.config', got '%v'", db.Meta["key"])
	}
	if db.Meta["pattern"] != "config_properties" {
		t.Errorf("expected pattern 'config_properties', got '%v'", db.Meta["pattern"])
	}
}

// TestSpringConfig_SupportedLanguages 验证支持的语言。
func TestSpringConfig_SupportedLanguages(t *testing.T) {
	ext := &springconfig.SpringConfigExtractor{}
	langs := ext.SupportedLanguages()
	if len(langs) != 2 {
		t.Fatalf("expected 2 languages, got %d", len(langs))
	}
	if langs[0] != "java" || langs[1] != "kotlin" {
		t.Errorf("expected [java, kotlin], got %v", langs)
	}
}

// TestSpringConfig_EmptyInput 验证空输入不产生契约。
func TestSpringConfig_EmptyInput(t *testing.T) {
	src := []byte(`package com.example;
public class NoConfig {
    private String name;
}
`)
	ext := &springconfig.SpringConfigExtractor{}
	got := ext.Extract("NoConfig.java", src, store)

	if len(got) != 0 {
		t.Fatalf("expected 0 contracts, got %d; details: %+v", len(got), got)
	}
}

var store = memstore.NewMemoryStore(nil, nil)
