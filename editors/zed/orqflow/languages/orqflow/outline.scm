(declaration
  name: (identifier) @name) @item

(type_alias
  name: (identifier) @name) @item

(flow_start
  receiver: (qualified_identifier) @name) @item

(flow_call
  name: (identifier) @name) @item

(flow_receive
  name: (identifier) @name) @item

(flow_step
  name: (identifier) @name) @item

(flow_task
  name: (identifier) @name) @item

(flow_wait
  name: (identifier) @name) @item

(flow_timer
  name: (identifier) @name) @item

(flow_terminal
  name: (identifier) @name) @item

(flow_end
  name: (identifier) @name) @item

(choose_gateway
  name: (identifier) @name) @item

(fork_gateway
  name: (identifier) @name) @item

(join_gateway
  name: (identifier) @name) @item

(race_gateway
  name: (identifier) @name) @item

(repeat_gateway
  name: (identifier) @name) @item

(exclusive_gateway
  name: (identifier) @name) @item

(if_gateway
  name: (identifier) @name) @item

(loop_gateway
  name: (identifier) @name) @item

(parallel_gateway
  name: (identifier) @name) @item

(inclusive_gateway
  name: (identifier) @name) @item
