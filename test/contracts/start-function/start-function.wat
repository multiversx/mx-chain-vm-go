;; Declares a WebAssembly start function, which the engine runs as part of instantiation,
;; before any exported function can be called. The start function sets a global that the
;; "get" endpoint returns: a cold instance runs the start function, a reused (warm) one does
;; not, so with the start function allowed the same call can return different results.
;; Used to check that DisallowStartFunctionFlag rejects such contracts, also from caches.
(module
  (type $void (func))
  (import "env" "bigIntNew" (func $bigIntNew (param i64) (result i32)))
  (import "env" "bigIntFinishUnsigned" (func $bigIntFinishUnsigned (param i32)))
  (global $marker (mut i64) (i64.const 0))
  (memory $mem 2)
  (func $start (type $void)
    (global.set $marker (i64.const 42))
  )
  (start $start)
  (func $init (type $void))
  (func $get (type $void)
    (call $bigIntFinishUnsigned (call $bigIntNew (global.get $marker)))
  )
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "get" (func $get))
)
