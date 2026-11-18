;; Imports a VM hook declared with an externref parameter. The signature is wrong for the hook,
;; and Singlepass panics while compiling an import with a reference-typed parameter, so without
;; DisallowRefParamsFlag the contract never gets as far as the signature check at instantiation.
;; Used to check that DisallowRefParamsFlag rejects such contracts before compilation.
(module
  (type $void (func))
  (import "env" "bigIntNew" (func $bigIntNew (param externref)))
  (memory $mem 2)
  (func $init (type $void))
  (export "memory" (memory $mem))
  (export "init" (func $init))
)
