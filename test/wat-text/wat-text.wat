;; A contract in WebAssembly TEXT format. The scenario deploys this file as it is (`file:`
;; passes the bytes unchanged), not assembled to binary.
;;
;; It also declares a start function, which the engine runs during instantiation: it writes 42
;; at address 0. `init` and `getMarker` both return that byte, so the deploy shows whether the
;; start function ran.
(module
  (import "env" "int64finish" (func $int64finish (param i64)))
  (memory $mem 2)
  (func $start
    (i32.store8 (i32.const 0) (i32.const 42)))
  (start $start)
  (func $init
    (call $int64finish (i64.load8_u (i32.const 0))))
  (func $getMarker
    (call $int64finish (i64.load8_u (i32.const 0))))
  (export "memory" (memory $mem))
  (export "init" (func $init))
  (export "getMarker" (func $getMarker)))
