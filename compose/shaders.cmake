find_program(FXC fxc HINTS "${sdk}/bin/${ver}/x64" REQUIRED)
function(shader name source)
  set(header "${CMAKE_CURRENT_BINARY_DIR}/${name}.h")
  add_custom_command(OUTPUT "${header}"
    COMMAND "${FXC}" /nologo /WX /O3 /T cs_5_0 /E main /Vn ${name} /Fh "${header}" "${CMAKE_CURRENT_SOURCE_DIR}/${source}"
    DEPENDS "${source}" VERBATIM)
  target_sources(backends PRIVATE "${header}")
endfunction()
shader(camera_cs motion/camera.hlsl)
shader(view_cs debug/view.hlsl)
target_sources(backends PRIVATE compose/pass.cpp)
