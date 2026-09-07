package queryserv

import toolscontract "github.com/winezer0/codeindex/tools/toolscontract"

var _ toolscontract.QueryService = (*Service)(nil)
var _ toolscontract.SearchService = (*Service)(nil)
var _ toolscontract.FileService = (*Service)(nil)
var _ toolscontract.GraphQueryService = (*Service)(nil)
var _ toolscontract.AnalysisService = (*Service)(nil)
var _ toolscontract.AuditService = (*Service)(nil)
