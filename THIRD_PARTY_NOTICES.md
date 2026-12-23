# Third-party notices

ZacScript's original work is covered by the [MIT license](LICENSE). Third-party material retains its copyright notices and license terms below or in the referenced files.

## Crafting Interpreters

The compiler and VM began as a Go adaptation of the clox interpreter from Robert Nystrom's [Crafting Interpreters](https://github.com/munificent/craftinginterpreters). Its interpreter code is MIT-licensed under the [upstream license](https://github.com/munificent/craftinginterpreters/blob/master/LICENSE). The notice below applies to code adapted from it, not to the book's separately licensed prose or illustrations.

The unchanged Lox test fixtures retain their source revision and license in [testdata/conformance/lox/LICENSE](testdata/conformance/lox/LICENSE).

```text
Copyright (c) 2015 Robert Nystrom

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to
deal in the Software without restriction, including without limitation the
rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
sell copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS
IN THE SOFTWARE.
```

## Are We Fast Yet benchmarks

`benchmarks/awfy/list.zac`, `sieve.zac` and `towers.zac` are ports of the corresponding Lua files in [Are We Fast Yet](https://github.com/smarr/are-we-fast-yet/tree/18be3568b637d26f84fb6b2d2aa108436cd7cfb9/benchmarks/Lua). Those Lua files identify their derivation from the SOM benchmarks and carry this MIT notice:

```text
Copyright (c) 2016 Francois Perrad <francois.perrad@gadz.org>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the 'Software'), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED 'AS IS', WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

## Ruby spelling-test fixtures

The fixtures adapted from Ruby's `did_you_mean` retain the MIT notice and copyrights for Yuki Nishijima and Jian Weihang in [suggest_test.go](suggest_test.go).

## Playground dependencies

The playground uses Go's WebAssembly support and npm dependencies listed in [playground/package-lock.json](playground/package-lock.json). The build includes the project license, these notices, and the Go and installed npm license files in `licenses.txt` alongside the generated playground assets.
