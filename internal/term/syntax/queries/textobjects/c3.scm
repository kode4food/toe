(func_definition) @function.around
(func_definition body: (macro_func_body (compound_stmt) @function.inside))

[(struct_declaration) (bitstruct_declaration) (enum_declaration)] @class.around
(struct_declaration body: (struct_body) @class.inside)
(bitstruct_declaration body: (bitstruct_body) @class.inside)
(enum_declaration body: (enum_body) @class.inside)
