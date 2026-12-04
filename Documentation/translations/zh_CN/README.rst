.. SPDX-License-Identifier: BSD-3-Clause
.. Copyright (C) 2025-2026, Shu De Zheng <imchuncai@gmail.com>. All Rights Reserved.

====================
Umem-cache-client-Go
====================
Umem-cache-client-Go是Umem-cache的Go客户端，它同时也是
`Umem-cache <https://github.com/imchuncai/umem-cache>`_ 的测试项目。

Multilingual 多语言
==================

- `简体中文 <https://github.com/imchuncai/umem-cache-client-Go/tree/master/Documentation/translations/zh_CN/README.rst>`_

测试源码
=======
::

	make SRC=../umem-cache

测试可执行文件
============
::

	make EXE=../umem-cache/umem-cache RAFT=0 TLS=0 DEBUG=0
