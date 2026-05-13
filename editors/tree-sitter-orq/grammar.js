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
        $.flow_receive,
        $.flow_step,
        $.flow_task,
        $.flow_timer,
        $.flow_terminal,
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

    comment: () => token(seq("//", /.*/)),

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
        choice("entity", "event", "command", "enum", "receiver", "cube", "flow", "layout"),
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
        choice("accepts", "emits", "input", "output", "error"),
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
      prec.right(seq("task", field("name", $.identifier), repeat($._flow_modifier), optional($.edge))),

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
        seq("repeat", optional(seq("when", $.condition)), $.edge),
        seq("exit", optional("default"), $.edge),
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

    builtin_type: () => choice("uuid", "string", "decimal", "int32", "int64", "bool"),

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
