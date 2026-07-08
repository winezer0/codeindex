package platconf

import (
	"os"
	"path/filepath"
)

// Gortex 将所有用户侧数据统一存放在一棵目录树下
// 默认根目录：$HOME/.gortex，配置文件、缓存、持久化存储、下载模型、会话记忆全部集中在此
// 方便统一查找、备份或彻底清理
//
// 同时兼容 XDG 基础目录规范作为自定义路径出口：
// 若环境变量 XDG_CONFIG_HOME / XDG_DATA_HOME / XDG_CACHE_HOME 配置为绝对路径，则优先生效
// 对应分类数据会存放至 "<XDG_*_HOME>/gortex"（标准XDG目录结构），不再放入统一的 ~/.gortex
// 既满足遵循XDG规范的系统、沙箱环境、单元测试场景，又给普通用户提供单一目录简化管理
const (
	// gortexDir：启用XDG环境变量覆盖时，各类XDG根目录下的gortex子文件夹名
	gortexDir = "gortex"
	// homeDir：未配置XDG环境变量时，用户家目录下统一根目录 .gortex
	homeDir = ".gortex"
	// cacheSub：统一目录模式下，缓存子目录标识 cache
	// 若使用XDG_CACHE_HOME覆盖，该子路径不再追加（XDG缓存目录本身已专属缓存用途）
	cacheSub = "cache"
)

// Home 返回Gortex统一用户根目录 $HOME/.gortex
// 无法读取用户家目录时，降级使用临时目录下的 .gortex
// 未配置XDG环境变量时，缓存、存储、模型、记忆等子目录均以此目录为根
func Home() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), homeDir)
	}
	return filepath.Join(home, homeDir)
}

// unifiedDir 解析某一类XDG分类对应的Gortex根目录
// 规则：若环境变量envVar存在且为绝对路径，使用标准XDG路径 <envVar>/gortex；
// 否则归入统一 ~/.gortex 目录，通过 homeSub 区分缓存/配置数据（缓存传"cache"，其余传空）
//
// 环境变量仅识别绝对路径，相对路径直接忽略，符合XDG基础目录规范要求：
// 若变量值为相对路径，程序必须忽略该配置
func unifiedDir(envVar, homeSub string) string {
	if v := os.Getenv(envVar); v != "" && filepath.IsAbs(v) {
		return filepath.Join(v, gortexDir)
	}
	return filepath.Join(Home(), homeSub)
}

// ConfigDir 配置文件目录，存放 config.yaml、servers.toml
// 默认：~/.gortex
// 配置绝对路径 XDG_CONFIG_HOME 时，路径变更为 <XDG_CONFIG_HOME>/gortex
func ConfigDir() string { return unifiedDir("XDG_CONFIG_HOME", "") }

// DataDir 持久化长期数据根目录（磁盘数据库、下载模型、会话记忆）
// 默认：~/.gortex
// 配置绝对路径 XDG_DATA_HOME 时，路径变更为 <XDG_DATA_HOME>/gortex
func DataDir() string { return unifiedDir("XDG_DATA_HOME", "") }

// CacheDir 临时可清理缓存目录，存放守护进程socket、pid文件、日志、快照、求值/向量缓存
// 默认：~/.gortex/cache
// 配置绝对路径 XDG_CACHE_HOME 时，路径变更为 <XDG_CACHE_HOME>/gortex.
func CacheDir() string { return unifiedDir("XDG_CACHE_HOME", cacheSub) }

// OSCacheDir 兼容旧版代码接口，历史逻辑依赖 os.UserCacheDir() 获取缓存根目录
func OSCacheDir() string { return CacheDir() }

// StoreDir 代码图持久化数据库存储目录：<DataDir>/store
// 默认路径 ~/.gortex/store
func StoreDir() string { return filepath.Join(DataDir(), "store") }

// ModelsDir 存放下载的向量嵌入模型：<DataDir>/models
// 模型放置在DataDir而非CacheDir，避免清理缓存时丢失数百MB的模型文件
func ModelsDir() string { return filepath.Join(DataDir(), "models") }

// MemoriesDir 跨会话开发记忆持久化目录：<DataDir>/memories
// 默认路径 ~/.gortex/memories
func MemoriesDir() string { return filepath.Join(DataDir(), "memories") }
