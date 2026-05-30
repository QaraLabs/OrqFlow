const commaSep1 = (rule) => seq(rule, repeat(seq(",", rule)), optional(","));

module.exports = grammar({
  name: "orq",

  extras: ($) => [/\s/, $.comment],

  word: ($) => $.identifier,

  rules: {
    source_file: ($) => repeat($._item),

    _item: ($) =>
      choice(
        $.terminator,
        $.attribute,
        $.syntax_declaration,
        $.package_declaration,
        $.option_declaration,
        $.import_declaration,
        $.backends_block,
        $.type_alias,
        $.declaration,
        $.field_declaration,
        $.relation_declaration,
        $.reference_statement,
        $.keyword_assignment,
        $.assignment,
        $.retry_block,
        $.error_route,
        $.fail_route,
        $.flow_start,
        $.flow_call,
        $.flow_receive,
        $.flow_step,
        $.flow_task,
        $.flow_wait,
        $.flow_timer,
        $.flow_terminal,
        $.flow_end,
        $.choose_gateway,
        $.fork_gateway,
        $.join_gateway,
        $.race_gateway,
        $.repeat_gateway,
        $.exclusive_gateway,
        $.if_gateway,
        $.loop_gateway,
        $.parallel_gateway,
        $.inclusive_gateway,
        $.route,
        $.layout_block,
        $.returns_statement,
      ),

    terminator: () => ";",

    comment: () =>
      token(choice(seq("//", /.*/), seq("/*", /[^*]*\*+([^/*][^*]*\*+)*/, "/"))),

    syntax_declaration: ($) => seq("syntax", "=", $.string),

    package_declaration: ($) => seq("package", $.qualified_identifier),

    option_declaration: ($) => seq("option", field("name", $.identifier), "=", $._value),

    import_declaration: ($) => seq("import", $.string, field("alias", $.identifier)),

    backends_block: ($) =>
      seq(
        "backends",
        "{",
        repeat(choice($.terminator, $.backend_entry)),
        "}",
      ),

    backend_entry: ($) =>
      prec.right(seq(
        field("name", $.identifier),
        optional(seq("=", commaSep1(field("source", $.identifier)))),
        optional($.attribute),
      )),

    type_alias: ($) =>
      seq(
        "type",
        field("name", $.identifier),
        choice(seq("=", $._type), $.block),
      ),

    declaration: ($) =>
      seq(
        choice("entity", "event", "command", "enum", "receiver", "cube", "task", "flow", "layout"),
        field("name", $.identifier),
        $.block,
      ),

    block: ($) => seq("{", repeat($._item), "}"),

    attribute: ($) =>
      seq("@", field("name", $.identifier), optional($.argument_list)),

    argument_list: ($) => seq("(", optional(commaSep1(choice($.assignment, $._value))), ")"),

    field_declaration: ($) =>
      seq(
        field("name", $.identifier),
        ":",
        field("type", $._type),
        optional(seq("=", $.number)),
      ),

    relation_declaration: ($) =>
      seq(
        "relation",
        field("name", $.identifier),
        ":",
        field("type", $._type),
        "by",
        $.identifier,
        "->",
        $.qualified_identifier,
      ),

    reference_statement: ($) =>
      seq(
        choice("accepts", "emits", "input", "output", "error", "undo"),
        field("target", $.qualified_identifier),
      ),

    keyword_assignment: ($) =>
      seq(
        choice("backend", "idempotency_key", "timeout", "max_attempts", "backoff"),
        "=",
        $._value,
      ),

    assignment: ($) => seq(field("name", $.identifier), "=", $._value),

    retry_block: ($) => seq("retry", $.block),

    error_route: ($) => seq("on_error", field("error", $.identifier), $.edge),

    fail_route: ($) => seq("on_fail", $.edge),

    returns_statement: ($) => seq("returns", $.qualified_identifier),

    flow_start: ($) =>
      prec.right(seq("start", field("receiver", $.qualified_identifier), repeat($._flow_modifier), $.edge)),

    flow_call: ($) =>
      prec.right(seq(
        "call",
        field("name", $.identifier),
        field("cube", $.qualified_identifier),
        repeat($._flow_modifier),
        optional($.edge),
        optional($.block),
      )),

    flow_receive: ($) =>
      prec.right(seq(
        "receive",
        field("name", $.identifier),
        optional(seq("=", field("receiver", $.qualified_identifier))),
        repeat($._flow_modifier),
        optional($.edge),
      )),

    flow_step: ($) =>
      prec.right(seq(
        "step",
        field("name", $.identifier),
        "=",
        field("cube", $.qualified_identifier),
        repeat($._flow_modifier),
        optional($.edge),
      )),

    flow_task: ($) =>
      prec.right(seq(
        "task",
        field("name", $.identifier),
        optional(field("contract", $.qualified_identifier)),
        optional(seq("mode", $.identifier)),
        repeat($._flow_modifier),
        optional($.edge),
      )),

    flow_wait: ($) =>
      prec.right(seq(
        "wait",
        field("name", $.identifier),
        choice(field("receiver", $.qualified_identifier), $.duration),
        optional(seq("timeout", $.duration)),
        repeat($._flow_modifier),
        optional($.edge),
      )),

    flow_timer: ($) =>
      prec.right(seq(
        "timer",
        field("name", $.identifier),
        "=",
        $.duration,
        repeat($._flow_modifier),
        optional($.edge),
      )),

    flow_terminal: ($) =>
      seq(choice("kill", "finish"), field("name", $.identifier), repeat($._flow_modifier)),

    flow_end: ($) =>
      prec.right(seq(
        "end",
        choice("ok", "failure", "cancel"),
        field("name", $.identifier),
        optional(seq("returns", $.qualified_identifier)),
        optional("rollback"),
        repeat($._flow_modifier),
      )),

    choose_gateway: ($) =>
      seq("choose", field("name", $.identifier), optional(seq("mode", $.identifier)), repeat($._flow_modifier), $.block),

    fork_gateway: ($) =>
      seq("fork", field("name", $.identifier), repeat($._flow_modifier), $.block),

    join_gateway: ($) =>
      prec.right(seq(
        "join",
        field("name", $.identifier),
        "wait",
        choice("all", "any", seq("quorum", $.number)),
        repeat($._flow_modifier),
        $.block,
        optional($.edge),
      )),

    race_gateway: ($) =>
      seq("race", field("name", $.identifier), repeat($._flow_modifier), $.block),

    repeat_gateway: ($) =>
      seq(
        "repeat",
        field("name", $.identifier),
        "timeout",
        $.duration,
        $.edge,
        $.block,
      ),

    exclusive_gateway: ($) =>
      seq("exclusive", field("name", $.identifier), repeat($._flow_modifier), $.block),

    if_gateway: ($) =>
      seq(
        "if",
        field("name", $.identifier),
        "when",
        $.condition,
        repeat($._flow_modifier),
        $.block,
      ),

    loop_gateway: ($) =>
      seq("loop", field("name", $.identifier), repeat($._flow_modifier), $.block),

    parallel_gateway: ($) =>
      seq("parallel", field("name", $.identifier), repeat($._flow_modifier), $.block),

    inclusive_gateway: ($) =>
      seq("inclusive", field("name", $.identifier), repeat($._flow_modifier), $.block),

    route: ($) =>
      choice(
        seq("when", $.condition, $.edge),
        seq("default", $.edge),
        seq("on", choice(seq("wait", $.qualified_identifier), seq("time", $.duration)), $.edge),
        seq("again", optional(seq("when", $.condition)), "after", $.duration, $.edge),
        seq("repeat", optional(seq("when", $.condition)), $.edge),
        seq("exit", optional(choice("default", seq("when", $.condition))), $.edge),
        seq($.identifier, optional("optional")),
        $.edge,
      ),

    edge: ($) => seq("->", field("target", $.identifier), repeat($._flow_modifier)),

    layout_block: ($) => seq("block", field("name", $.identifier), "at", $.number, ",", $.number),

    _flow_modifier: ($) => choice(seq("color", $.identifier), seq("note", $.string)),

    condition: ($) =>
      repeat1(
        choice(
          $.identifier,
          $.string,
          $.number,
          $.duration,
          $.boolean,
          $.null,
          $.comparison_operator,
          $.logical_operator,
          "(",
          ")",
          ".",
        ),
      ),

    _type: ($) => choice($.builtin_type, $.array_type, $.qualified_identifier),

    array_type: ($) => seq(field("type", choice($.builtin_type, $.qualified_identifier)), "[", "]"),

    builtin_type: () =>
      choice(
        "uuid",
        "string",
        "bool",
        "int",
        "int32",
        "int64",
        "uint",
        "uint32",
        "uint64",
        "float32",
        "float64",
        "decimal",
        "bytes",
      ),

    _value: ($) =>
      choice(
        $.string,
        $.duration,
        $.number,
        $.boolean,
        $.null,
        $.array_literal,
        $.qualified_identifier,
      ),

    array_literal: ($) => seq("[", optional(commaSep1($._value)), "]"),

    qualified_identifier: ($) => seq($.identifier, repeat(seq(".", $.identifier))),

    identifier: () => /[A-Za-z_][A-Za-z0-9_-]*/,

    string: () => token(seq('"', repeat(choice(/[^"\\]/, /\\./)), '"')),

    duration: () => /\d+(ms|s|m|h)/,

    number: () => /-?\d+/,

    boolean: () => choice("true", "false"),

    null: () => "null",

    comparison_operator: () => choice("==", "!=", ">=", "<=", ">", "<"),

    logical_operator: () => choice("&&", "||", "!"),
  },
});
