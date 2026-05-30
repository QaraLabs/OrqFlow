[
  "syntax"
  "package"
  "option"
  "import"
  "type"
  "entity"
  "event"
  "command"
  "enum"
  "backends"
  "receiver"
  "cube"
  "flow"
  "layout"
  "relation"
  "accepts"
  "returns"
  "emits"
  "backend"
  "idempotency_key"
  "timeout"
  "input"
  "output"
  "error"
  "on_error"
  "on_fail"
  "undo"
  "retry"
  "max_attempts"
  "backoff"
  "start"
  "call"
  "receive"
  "step"
  "task"
  "wait"
  "timer"
  "kill"
  "finish"
  "end"
  "exclusive"
  "choose"
  "loop"
  "fork"
  "parallel"
  "inclusive"
  "race"
  "join"
  "if"
  "repeat"
  "again"
  "exit"
  "mode"
  "after"
  "when"
  "default"
  "block"
  "at"
  "by"
  "color"
  "note"
] @keyword

[
  "->"
  "="
  "=="
  "!="
  ">="
  "<="
  ">"
  "<"
  "&&"
  "||"
  "!"
] @operator

[
  "{"
  "}"
  "["
  "]"
  "("
  ")"
] @punctuation.bracket

[
  ":"
  ","
  "."
] @punctuation.delimiter

(terminator) @punctuation.delimiter

(comment) @comment
(string) @string
(number) @number
(duration) @number
(boolean) @boolean
(null) @constant.builtin
(attribute name: (identifier) @attribute)

(builtin_type) @type.builtin
(array_type type: (_) @type)
(qualified_identifier) @type

(declaration name: (identifier) @type)
(type_alias name: (identifier) @type)
(field_declaration name: (identifier) @property)
(relation_declaration name: (identifier) @property)
(reference_statement target: (qualified_identifier) @type)
(assignment name: (identifier) @property)
(error_route error: (identifier) @constant)
(error_route (edge target: (identifier) @function))
(fail_route (edge target: (identifier) @function))
(flow_start receiver: (qualified_identifier) @function)
(flow_call name: (identifier) @function)
(flow_receive name: (identifier) @function)
(flow_step name: (identifier) @function)
(flow_task name: (identifier) @function)
(flow_wait name: (identifier) @function)
(flow_timer name: (identifier) @function)
(flow_terminal name: (identifier) @function)
(flow_end name: (identifier) @function)
(choose_gateway name: (identifier) @function)
(fork_gateway name: (identifier) @function)
(join_gateway name: (identifier) @function)
(race_gateway name: (identifier) @function)
(repeat_gateway name: (identifier) @function)
(exclusive_gateway name: (identifier) @function)
(if_gateway name: (identifier) @function)
(loop_gateway name: (identifier) @function)
(parallel_gateway name: (identifier) @function)
(inclusive_gateway name: (identifier) @function)
(route (edge target: (identifier) @function))
(layout_block name: (identifier) @function)
