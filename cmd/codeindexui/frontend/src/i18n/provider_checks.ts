import type { Locale } from './index'

const checkNames: Record<string, [string, string]> = {
  text_response: ['文本响应', 'Text response'],
  tool_name: ['工具名称', 'Tool name'],
  json_arguments: ['JSON 参数', 'JSON arguments'],
  finish_reason: ['结束原因', 'Finish reason'],
  stream_text: ['真实文本流验证', 'Text streaming verification'],
  stream_tool: ['真实工具流验证', 'Tool streaming verification'],
  route_json: ['路由 JSON 格式', 'Route JSON format'],
  route_multiple_drafts: ['多路由结果', 'Multiple route drafts'],
  route_hierarchy: ['路由层级解析', 'Route hierarchy'],
  route_binding: ['路由源码绑定', 'Route source binding'],
  text: ['文本响应', 'Text response'],
  production_tool: ['生产工具调用', 'Production tool call'],
}

// The current report contract carries English diagnostics rather than reason codes.
// Keep their presentation mapping here; preserve unknown upstream text separately.
const reasons: Record<string, string> = {
  'non-empty text received': '已收到非空的文本响应，并正常结束。',
  'valid JSON arguments received': 'JSON 参数结构及参数值符合要求。',
  'route response is not valid JSON': '路由响应不是合法的 JSON。',
  'route anchors do not match app.go registration and handler locations': '源码锚点与 app.go 中实际的路由注册位置或处理函数位置不一致。',
  'route response did not terminate normally': '路由响应未正常结束，无法继续验证。',
  'route validation blocked by response format': '响应格式未通过前置检查，本项尚无法验证。',
  'text response empty or not normally terminated': '文本响应为空或未正常结束。',
  'real streaming request or response missing': '没有收到成功的真实流式请求和响应，不能判定流式通过。',
  'streaming probe was not executed': '尚未执行该流式探测。',
  'streaming evidence capture limit reached': '流式证据达到保存上限，无法仅凭当前记录确认完整性。',
  'streaming events or normal termination missing': '响应缺少合法流式事件或正常终止标记。',
  'real streaming events and normal termination verified': '已验证真实流式请求、响应事件及正常终止标记。',
  deadline_exceeded: '请求超时。',
  network_failure: '网络传输失败。',
  'non-empty streamed text received': '已收到非空的流式文本响应。',
  'empty streamed text': '流式文本响应为空。',
  'no tool call received': '未收到工具调用。',
  'no tool arguments received': '未收到工具调用参数。',
  'expected exactly one mgsast_protocol_probe call': '预期收到且仅收到一次 mgsast_protocol_probe 工具调用，实际响应不符合要求。',
  'valid streamed JSON arguments received': '已收到有效的流式 JSON 参数。',
  'tool arguments are empty': '工具调用参数为空。',
  'tool arguments are not valid JSON': '工具调用参数不是有效的 JSON。',
  'tool arguments do not match the requested values': '工具调用参数与要求的值不一致。',
  'finish reason missing': '响应缺少结束原因。',
  'empty route response': '路由检查响应为空。',
  'no route drafts received': '未收到路由结果。',
  'route hierarchy was not resolved': '未解析出要求的路由层级。',
  'route bindings were not received': '未收到路由源码绑定信息。',
  'route response is not canonical JSON': '路由响应不符合要求的 JSON 结构。',
  'route drafts could not be decoded': '无法解码路由结果。',
  'route bindings could not be decoded': '无法解码路由源码绑定信息。',
  'route response contains trailing content': '路由 JSON 后含有额外内容。',
  'canonical route JSON received': '已收到符合要求的路由 JSON。',
  'two route drafts received': '已收到两条路由结果。',
  'parent /api and child routes resolved': '已解析出父路径 /api 及其子路由。',
  'expected /api/users and /api/login with their requested methods': '预期得到 GET /api/users 和 POST /api/login，实际路径或请求方法不符合要求。',
  'Handler, registration, and evidence anchors received': '已收到处理函数、路由注册位置和证据的源码锚点。',
  'Handler, registration, or evidence anchors are incomplete': '处理函数、路由注册位置或证据的源码锚点不完整。',
  'multi-tool call name or arguments are invalid': '多工具调用的名称或参数无效。',
  'multi-tool calls are incomplete or not uniquely identified': '多工具调用不完整，或调用标识不唯一。',
  'two independent calls preserved in one assistant response': '同一响应中完整保留了两次独立工具调用。',
  'expected exactly one audit probe tool call': '预期收到且仅收到一次审计探测工具调用，实际响应不符合要求。',
  'unexpected tool name': '返回的工具名称与要求不一致。',
  'production Auditor stage arguments are incomplete': '生产审计阶段的工具参数不完整。',
  'complete production Auditor stage arguments received': '已收到完整的生产审计阶段工具参数。',
  'text response did not match the required acknowledgement': '文本响应与要求的确认内容不一致。',
  'production tool call was incomplete': '生产工具调用不完整。',
  'empty response': '响应为空。',
  credential_unavailable: 'API Key 认证失败或不可用。',
  protocol_incompatible: '响应未通过协议检查。',
  transport_error: '请求传输失败。',
  probe_error: '检查执行发生错误。',
  safe_transient: '请求遇到可重试的临时错误。',
  outcome_unknown: '请求结果未知，无法确认是否已完成。',
  permanent: '请求遇到不可重试的错误。',
  resource_exhausted: '服务资源或配额已耗尽。',
}

const englishCategories: Record<string, string> = {
  credential_unavailable: 'API key authentication failed or the key is unavailable.',
  protocol_incompatible: 'The response did not pass the protocol checks.',
  transport_error: 'Request transport failed.',
  probe_error: 'An error occurred while running the check.',
  safe_transient: 'The request encountered a retryable transient error.',
  outcome_unknown: 'The request outcome is unknown; completion could not be confirmed.',
  permanent: 'The request encountered a non-retryable error.',
  resource_exhausted: 'Service resources or quota were exhausted.',
}

// providerCheckName localizes known check and capacity sample names.
export function providerCheckName(locale: Locale, name: string): string {
  return checkNames[name]?.[locale === 'zh-CN' ? 0 : 1] ?? name.replaceAll('_', ' ')
}

// providerCheckReason localizes known diagnostics without guessing upstream errors.
export function providerCheckReason(locale: Locale, detail: string, check?: { name: string; supported: boolean }): string | undefined {
  if (check?.supported && check.name === 'finish_reason' && detail) {
    return locale === 'zh-CN' ? `已收到响应结束原因：${detail}。` : `Response finish reason received: ${detail}.`
  }
  if (check?.supported && check.name === 'tool_name' && detail) {
    return locale === 'zh-CN' ? `已收到预期的工具调用：${detail}。` : `Expected tool call received: ${detail}.`
  }
  if (Object.hasOwn(reasons, detail)) return locale === 'zh-CN' ? reasons[detail] : englishCategories[detail] ?? detail
  if (detail.startsWith('route schema mismatch: ')) return locale === 'zh-CN' ? `路由 JSON 结构不符合约定：${detail.slice('route schema mismatch: '.length).replace('json: unknown field', '未知字段')}` : detail
  if (detail.startsWith('unexpected tool finish reason: ')) return locale === 'zh-CN' ? `工具调用未正常结束，结束原因：${detail.slice('unexpected tool finish reason: '.length) || '缺失'}。` : detail
  const drafts = /^expected 2 route drafts, received (\d+)$/.exec(detail)
  if (drafts) return locale === 'zh-CN' ? `预期收到两条路由结果，实际收到 ${drafts[1]} 条。` : detail
  const calls = /^expected 2 calls in one response, received (\d+)$/.exec(detail)
  if (calls) return locale === 'zh-CN' ? `预期同一响应中包含两次工具调用，实际收到 ${calls[1]} 次。` : detail
  if (detail.startsWith('route profile failed: ')) return locale === 'zh-CN' ? '路由检查执行失败，请查看原始错误详情。' : 'The route check could not complete. See the original error details.'
  return undefined
}
