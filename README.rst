.. SPDX-License-Identifier: BSD-3-Clause
.. Copyright (C) 2025-2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

====================
Umem-cache-client-Go
====================
Umem-cache-client-Go is an Umem-cache client written in Go. This is also the
test project of `Umem-cache <https://github.com/imchuncai/umem-cache>`_.

Multilingual 多语言
==================

- `简体中文 <https://github.com/imchuncai/umem-cache-client-Go/tree/master/Documentation/translations/zh_CN/README.rst>`_

Test Source Code
================
::

	make SRC=../umem-cache

Test Executable
===============
::

	make EXE=../umem-cache/umem-cache RAFT=0 TLS=0 DEBUG=0
