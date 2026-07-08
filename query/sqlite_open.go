package query

import (
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// openSQLite 打开 SQLite 图数据库，返回 graph_store.Store 接口。
// 封装在独立文件，便于按需替换后端实现。
func openSQLite(path string) (graph_store.Store, error) {
	s, err := graph_sqlite.Open(path)
	if err != nil {
		return nil, err
	}
	return s, nil
}
