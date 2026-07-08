package languages

import (
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/protobuf"
)

type ProtobufExtractor struct {
	lang *sitter.Language
}

func NewProtobufExtractor() *ProtobufExtractor {
	return &ProtobufExtractor{lang: protobuf.GetLanguage()}
}

func (e *ProtobufExtractor) Language() string     { return "protobuf" }
func (e *ProtobufExtractor) Extensions() []string { return []string{".proto"} }

func (e *ProtobufExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	tree, err := prequery.ParseFile(src, e.lang)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: int(root.EndPoint().Row) + 1,
		Language: "protobuf",
	}
	result.Nodes = append(result.Nodes, fileNode)
	seen := make(map[string]bool)

	for i := 0; i < int(root.NamedChildCount()); i++ {
		child := root.NamedChild(i)
		switch child.Type() {
		case "message":
			e.extractMessage(child, src, filePath, fileNode.ID, seen, result)
		case "service":
			e.extractService(child, src, filePath, fileNode.ID, seen, result)
		case "enum":
			e.extractEnum(child, src, filePath, fileNode.ID, seen, result)
		case "import":
			e.extractImport(child, src, filePath, fileNode.ID, result)
		}
	}

	return result, nil
}

func (e *ProtobufExtractor) extractMessage(node *sitter.Node, src []byte, filePath, fileID string, seen map[string]bool, result *basetypes.ExtractionResult) {
	name := findProtoName(node, "message_name", src)
	if name == "" || seen[name] {
		return
	}
	seen[name] = true
	id := filePath + "::" + name
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: int(node.StartPoint().Row) + 1, EndLine: int(node.EndPoint().Row) + 1,
		Language: "protobuf", Meta: map[string]any{"proto_type": "message"},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: int(node.StartPoint().Row) + 1,
	})

	for j := 0; j < int(node.NamedChildCount()); j++ {
		body := node.NamedChild(j)
		if body.Type() == "message_body" {
			for k := 0; k < int(body.NamedChildCount()); k++ {
				field := body.NamedChild(k)
				if field.Type() == "field" {
					fieldName := findDirectIdent(field, src)
					if fieldName != "" {
						fieldID := id + "." + fieldName
						if !seen[fieldID] {
							seen[fieldID] = true
							result.Nodes = append(result.Nodes, &basetypes.Node{
								ID: fieldID, Kind: basetypes.KindVariable, Name: fieldName,
								FilePath: filePath, StartLine: int(field.StartPoint().Row) + 1, EndLine: int(field.EndPoint().Row) + 1,
								Language: "protobuf",
							})
							result.Edges = append(result.Edges, &basetypes.Edge{
								From: fieldID, To: id, Kind: basetypes.EdgeMemberOf,
								FilePath: filePath, Line: int(field.StartPoint().Row) + 1,
							})
						}
					}
				}
			}
		}
	}
}

func (e *ProtobufExtractor) extractService(node *sitter.Node, src []byte, filePath, fileID string, seen map[string]bool, result *basetypes.ExtractionResult) {
	name := findProtoName(node, "service_name", src)
	if name == "" || seen[name] {
		return
	}
	seen[name] = true
	id := filePath + "::" + name

	var methods []string
	for j := 0; j < int(node.NamedChildCount()); j++ {
		child := node.NamedChild(j)
		if child.Type() == "rpc" {
			rpcName := findProtoName(child, "rpc_name", src)
			if rpcName != "" {
				methods = append(methods, rpcName)
			}
		}
	}

	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindInterface, Name: name,
		FilePath: filePath, StartLine: int(node.StartPoint().Row) + 1, EndLine: int(node.EndPoint().Row) + 1,
		Language: "protobuf", Meta: map[string]any{"methods": methods},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: int(node.StartPoint().Row) + 1,
	})

	for j := 0; j < int(node.NamedChildCount()); j++ {
		child := node.NamedChild(j)
		if child.Type() == "rpc" {
			rpcName := findProtoName(child, "rpc_name", src)
			if rpcName != "" {
				rpcID := id + "." + rpcName
				if !seen[rpcID] {
					seen[rpcID] = true
					result.Nodes = append(result.Nodes, &basetypes.Node{
						ID: rpcID, Kind: basetypes.KindMethod, Name: rpcName,
						FilePath: filePath, StartLine: int(child.StartPoint().Row) + 1, EndLine: int(child.EndPoint().Row) + 1,
						Language: "protobuf",
					})
					result.Edges = append(result.Edges, &basetypes.Edge{
						From: fileID, To: rpcID, Kind: basetypes.EdgeDefines,
						FilePath: filePath, Line: int(child.StartPoint().Row) + 1,
					})
					result.Edges = append(result.Edges, &basetypes.Edge{
						From: rpcID, To: id, Kind: basetypes.EdgeMemberOf,
						FilePath: filePath, Line: int(child.StartPoint().Row) + 1,
					})
				}
			}
		}
	}
}

func (e *ProtobufExtractor) extractEnum(node *sitter.Node, src []byte, filePath, fileID string, seen map[string]bool, result *basetypes.ExtractionResult) {
	name := findProtoName(node, "enum_name", src)
	if name == "" || seen[name] {
		return
	}
	seen[name] = true
	id := filePath + "::" + name
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: int(node.StartPoint().Row) + 1, EndLine: int(node.EndPoint().Row) + 1,
		Language: "protobuf", Meta: map[string]any{"proto_type": "enum"},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: int(node.StartPoint().Row) + 1,
	})
}

func (e *ProtobufExtractor) extractImport(node *sitter.Node, src []byte, filePath, fileID string, result *basetypes.ExtractionResult) {
	for j := 0; j < int(node.NamedChildCount()); j++ {
		child := node.NamedChild(j)
		if child.Type() == "string" {
			path := child.Content(src)
			if len(path) >= 2 {
				path = path[1 : len(path)-1]
			}
			result.Edges = append(result.Edges, &basetypes.Edge{
				From: fileID, To: "unresolved::import::" + path,
				Kind: basetypes.EdgeImports, FilePath: filePath, Line: int(node.StartPoint().Row) + 1,
			})
		}
	}
}

func findProtoName(node *sitter.Node, nameType string, src []byte) string {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		child := node.NamedChild(i)
		if child.Type() == nameType {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				id := child.NamedChild(j)
				if id.Type() == "identifier" {
					return id.Content(src)
				}
			}
			return child.Content(src)
		}
	}
	return ""
}

func findDirectIdent(node *sitter.Node, src []byte) string {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		child := node.NamedChild(i)
		if child.Type() == "identifier" {
			return child.Content(src)
		}
	}
	return ""
}

var _ basetypes.Extractor = (*ProtobufExtractor)(nil)
