[(ident) (ct_ident) (hash_ident)] @variable
(param name: (_) @variable.parameter)
(field_expr field: (access_ident (ident) @variable.other.member))
(struct_member_declaration (identifier_list (ident) @variable.other.member))
(module_declaration (path_ident (ident) @namespace))
(import_path (path_ident (ident) @namespace))
(module_resolution (ident) @namespace)

[(type_ident) (ct_type_ident)] @type
(base_type_name) @type.builtin
(attribute name: (at_ident) @attribute)
(const_ident) @constant
(builtin_const) @constant.builtin
["true" "false" "null"] @constant.builtin
[(integer_literal) (real_literal) (bytes_literal)] @constant.numeric
(char_literal) @constant.character
[(string_literal) (raw_string_literal)] @string
(escape_sequence) @constant.character.escape

(func_header name: (_) @function)
(macro_header name: (_) @function.macro)
(call_expr function: (ident_expr [(ident) (at_ident)] @function))
(call_expr function: (field_expr field: (access_ident (ident) @function.method)))
(call_expr function: (builtin) @function.builtin)

["fn" "macro"] @keyword.function
["module" "import"] @keyword.control.import
["if" "else" "switch" "case" "default" "nextcase"] @keyword.control.conditional
["for" "foreach" "foreach_r" "while" "do"] @keyword.control.repeat
["break" "continue" "return" "defer" "try" "catch"] @keyword.control
["struct" "union" "bitstruct" "enum" "interface" "distinct"] @keyword.storage.type
["const" "static" "extern" "tlocal" "inline"] @keyword.storage.modifier
["alias" "assert" "asm" "var" "faultdef" "faultset"] @keyword
["$if" "$else" "$endif" "$for" "$endfor" "$foreach" "$endforeach"
 "$switch" "$case" "$default" "$endswitch" "$assert" "$defined" "$embed"] @keyword.directive

["(" ")" "[" "]" "{" "}" "[<" ">]"] @punctuation.bracket
[";" "," ":" "::"] @punctuation.delimiter
["+" "-" "*" "/" "%" "=" "==" "!=" "<" ">" "<=" ">=" "&&" "||"
 "&" "|" "^" "!" "~" "<<" ">>" "." ".." "=>" "??" "?:" "!!"] @operator

[(line_comment) (block_comment)] @comment
(doc_comment) @comment.documentation
