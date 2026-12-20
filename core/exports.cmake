file(STRINGS core/exports.txt exports)
set(def "EXPORTS\n")
set(asm "EXTERN resolve:PROC\n.code\n")
set(names "nullptr,\n")
list(SORT exports COMPARE NATURAL)
set(index 0)
foreach(line IN LISTS exports)
  string(REPLACE " " ";" parts "${line}")
  list(GET parts 0 ordinal)
  list(GET parts 1 name)
  math(EXPR index "${index}+1")
  if(NOT ordinal EQUAL index)
    message(FATAL_ERROR "Non contiguous D3D11 ordinals")
  endif()
  string(APPEND names "\"${name}\",\n")
  string(APPEND def "  ${name}=proxy_${name} @${ordinal}\n")
  if(ordinal EQUAL 22 OR ordinal EQUAL 23)
    continue()
  endif()
  # x64 D3D11 exports use integer/pointer arguments. Stack arguments remain in place.
  string(APPEND asm "proxy_${name} PROC FRAME
 sub rsp, 88h
 .allocstack 88h
 .endprolog
 mov [rsp+20h], rcx
 mov [rsp+28h], rdx
 mov [rsp+30h], r8
 mov [rsp+38h], r9
 movdqu [rsp+40h], xmm0
 movdqu [rsp+50h], xmm1
 movdqu [rsp+60h], xmm2
 movdqu [rsp+70h], xmm3
 mov ecx, ${ordinal}
 call resolve
 mov rcx, [rsp+20h]
 mov rdx, [rsp+28h]
 mov r8, [rsp+30h]
 mov r9, [rsp+38h]
 movdqu xmm0, [rsp+40h]
 movdqu xmm1, [rsp+50h]
 movdqu xmm2, [rsp+60h]
 movdqu xmm3, [rsp+70h]
 add rsp, 88h
 jmp rax
proxy_${name} ENDP\n")
endforeach()
file(WRITE ${CMAKE_CURRENT_BINARY_DIR}/proxy.def "${def}")
file(WRITE ${CMAKE_CURRENT_BINARY_DIR}/exports.inc "${names}")
file(WRITE ${CMAKE_CURRENT_BINARY_DIR}/forward.asm "${asm}END\n")
