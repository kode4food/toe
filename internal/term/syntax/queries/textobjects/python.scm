; Functions
(function_definition) @function.around
(function_definition body: (block) @function.inside)

(lambda) @function.around
(lambda body: (_) @function.inside)

; Types
(class_definition) @class.around
(class_definition body: (block) @class.inside)

; Parameters and arguments
(parameters) @parameter.around
(parameters) @parameter.inside

(lambda_parameters) @parameter.around
(lambda_parameters) @parameter.inside

(argument_list) @parameter.around
(argument_list) @parameter.inside

; Call expressions
(call) @call.around
(call arguments: (argument_list) @call.inside)

; Dictionary entries
(pair) @entry.around
