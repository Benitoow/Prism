#pragma once
#include <cstdio>
#define CHECK(x)                                                               \
  do {                                                                         \
    if (!(x)) {                                                                \
      fprintf(stderr, "%s(%d): %s\n", __FILE__, __LINE__, #x);                 \
      return 1;                                                                \
    }                                                                          \
  } while (false)
