(identifier) @variable
(parameter (identifier) @variable.parameter)
(default_parameter (identifier) @variable.parameter)
(field (identifier) @variable.other.member)
(struct_member (identifier) @variable.other.member)
(member_expression "." (identifier) @variable.other.member)

(package_declaration (identifier) @namespace)
(import_declaration alias: (identifier) @namespace)
(foreign_block (identifier) @namespace)
(attribute (identifier) @attribute)
(tag) @attribute

(type (identifier) @type)
((type (identifier) @type.builtin)
  (#any-of? @type.builtin
    "bool" "byte" "int" "uint" "uintptr" "rune" "string" "cstring" "rawptr" "typeid" "any"
    "i8" "i16" "i32" "i64" "i128" "u8" "u16" "u32" "u64" "u128" "f16" "f32" "f64"))
(struct_declaration (identifier) @type "::")
(enum_declaration (identifier) @type "::")
(union_declaration (identifier) @type "::")
(bit_field_declaration (identifier) @type "::")

(procedure_declaration (identifier) @function (procedure (block)))
(overloaded_procedure_declaration (identifier) @function)
(call_expression function: (identifier) @function)

["import" "package"] @keyword.control.import
"proc" @keyword.function
["if" "else" "when" "switch" "case" "where"] @keyword.control.conditional
["for" "do" "continue"] @keyword.control.repeat
["return" "or_return" "break" "defer" (fallthrough_statement)] @keyword.control
["foreign" "using" "struct" "enum" "union" "distinct" "dynamic"
 "cast" "transmute" "auto_cast" "map" "bit_set" "matrix" "bit_field"] @keyword
["or_else" "in" "not_in"] @keyword.operator

[(number) (float)] @constant.numeric
[(boolean) (nil) (uninitialized)] @constant.builtin
[(string) (calling_convention)] @string
(character) @constant.character
(escape_sequence) @constant.character.escape

["(" ")" "[" "]" "{" "}"] @punctuation.bracket
["::" "->" "." "," ":" ";"] @punctuation.delimiter
[":=" "=" "+" "-" "*" "/" "%" "%%" ">" ">=" "<" "<=" "==" "!=" "~="
 "|" "~" "&" "&~" "<<" ">>" "||" "&&" "!" "^" ".." "..=" "..<" "?"] @operator
["@" "$"] @punctuation.special

[(comment) (block_comment)] @comment
