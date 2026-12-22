; Identifiers

(identifier) @variable

((identifier) @type
  (#match? @type "^[A-Z]"))

((identifier) @constant
  (#match? @constant "^[A-Z][A-Z0-9_]*$"))

((identifier) @variable.builtin
  (#match? @variable.builtin "^(self|cls)$"))

(attribute
  attribute: (identifier) @variable.other.member)

; Parameters and keyword arguments

(parameters (identifier) @variable.parameter)
(lambda_parameters (identifier) @variable.parameter)
(default_parameter
  name: (identifier) @variable.parameter)
(typed_parameter
  . (identifier) @variable.parameter)
(typed_default_parameter
  name: (identifier) @variable.parameter)
(parameters
  (list_splat_pattern (identifier) @variable.parameter))
(parameters
  (dictionary_splat_pattern (identifier) @variable.parameter))
(lambda_parameters
  (list_splat_pattern (identifier) @variable.parameter))
(lambda_parameters
  (dictionary_splat_pattern (identifier) @variable.parameter))
(typed_parameter
  (list_splat_pattern (identifier) @variable.parameter))
(typed_parameter
  (dictionary_splat_pattern (identifier) @variable.parameter))
(keyword_argument
  name: (identifier) @variable.parameter)

((parameters
  . (identifier) @variable.builtin)
  (#match? @variable.builtin "^(self|cls)$"))

; Imports

(import_statement
  name: (dotted_name (identifier) @namespace))
(import_statement
  name: (aliased_import
    name: (dotted_name (identifier) @namespace)))
(import_statement
  name: (aliased_import
    alias: (identifier) @namespace))
(import_from_statement
  module_name: (dotted_name (identifier) @namespace))
(import_from_statement
  module_name: (relative_import (dotted_name (identifier) @namespace)))
"__future__" @namespace

; Types

(class_definition
  name: (identifier) @type)
(class_definition
  superclasses: (argument_list (identifier) @type))

(type (identifier) @type)
(type (attribute attribute: (identifier) @type))
(type (binary_operator (identifier) @type))
(type (subscript (identifier) @type))
(generic_type (identifier) @type)

([
  (type (identifier) @type.builtin)
  (type (binary_operator (identifier) @type.builtin))
  (generic_type (identifier) @type.builtin)
]
  (#any-of? @type.builtin
    "bool" "bytearray" "bytes" "complex" "dict" "float" "frozenset" "int" "list" "object" "set"
    "str" "tuple" "type"))

; Functions

(function_definition
  name: (identifier) @function)

(call
  function: (identifier) @function)
(call
  function: (attribute
    attribute: (identifier) @function.method))

((call
  function: (identifier) @constructor)
  (#match? @constructor "^[A-Z]"))

((call
  function: (identifier) @function.builtin)
  (#any-of? @function.builtin
    "__import__" "abs" "aiter" "all" "anext" "any" "ascii" "bin" "bool" "breakpoint" "bytearray"
    "bytes" "callable" "chr" "classmethod" "compile" "complex" "delattr" "dict" "dir" "divmod"
    "enumerate" "eval" "exec" "filter" "float" "format" "frozenset" "getattr" "globals" "hasattr"
    "hash" "help" "hex" "id" "input" "int" "isinstance" "issubclass" "iter" "len" "list" "locals"
    "map" "max" "memoryview" "min" "next" "object" "oct" "open" "ord" "pow" "print" "property"
    "range" "repr" "reversed" "round" "set" "setattr" "slice" "sorted" "staticmethod" "str" "sum"
    "super" "tuple" "type" "vars" "zip"))

(decorator "@" @attribute)
(decorator (identifier) @attribute)
(decorator
  (attribute attribute: (identifier) @attribute))
(decorator
  (call function: (identifier) @attribute))
(decorator
  (call function: (attribute attribute: (identifier) @attribute)))

; Keywords

[
  "as"
  "assert"
  "del"
  "exec"
  "global"
  "nonlocal"
  "pass"
  "print"
  "with"
] @keyword

[
  "class"
  "type"
] @keyword.storage.type

[
  "def"
  "lambda"
] @keyword.function

[
  "async"
  "await"
  "except"
  "finally"
  "raise"
  "try"
] @keyword.control

[
  "return"
  "yield"
] @keyword.control.return

[
  "case"
  "elif"
  "else"
  "if"
  "match"
] @keyword.control.conditional

[
  "break"
  "continue"
  "for"
  "while"
] @keyword.control.repeat

[
  "from"
  "import"
] @keyword.control.import

[
  "and"
  "in"
  "is"
  "is not"
  "not"
  "not in"
  "or"
] @keyword.operator

(for_statement "in" @keyword.control.repeat)
(for_in_clause "in" @keyword.control.repeat)
(yield "from" @keyword.control.return)
(raise_statement "from" @keyword.control)

; Operators

[
  "!="
  "%"
  "%="
  "&"
  "&="
  "*"
  "**"
  "**="
  "*="
  "+"
  "+="
  "-"
  "-="
  "/"
  "//"
  "//="
  "/="
  ":="
  "<"
  "<<"
  "<<="
  "<="
  "="
  "=="
  ">"
  ">="
  ">>"
  ">>="
  "@="
  "^"
  "^="
  "|"
  "|="
  "~"
] @operator

(binary_operator "@" @operator)

; Punctuation

[
  "("
  ")"
  "["
  "]"
  "{"
  "}"
] @punctuation.bracket

[
  ","
  "."
  ":"
  ";"
  "->"
] @punctuation.delimiter

; Literals

(string) @string

(interpolation "{" @punctuation.special)
(interpolation "}" @punctuation.special)

[
  (escape_sequence)
  (escape_interpolation)
] @constant.character.escape

(integer) @constant.numeric.integer
(float) @constant.numeric.float

[
  (true)
  (false)
] @constant.builtin.boolean

[
  (none)
  (ellipsis)
] @constant.builtin

; Comments and docstrings

(comment) @comment

(module
  . (comment)*
  . (expression_statement (string) @comment.block.documentation))
(class_definition
  body: (block
    . (expression_statement (string) @comment.block.documentation)))
(function_definition
  body: (block
    . (expression_statement (string) @comment.block.documentation)))
