// A file system in memory, as Node's fs is called by Go's WebAssembly runtime: the server's photos of receipts.
type Node = { mode: number; data: Uint8Array; size: number; at: number };
type Done = (err: Error | null, value?: unknown) => void;

const DIR = 0o040000;
const FILE = 0o100000;
const constants = { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };

const fail = (code: string) => Object.assign(new Error(code), { code });

const clean = (path: string) => `/${path.split("/").filter((p) => p && p !== ".").join("/")}`;
const parent = (path: string) => clean(path.slice(0, path.lastIndexOf("/")));

export function memoryFiles() {
  const nodes = new Map<string, Node>([["/", { mode: DIR | 0o755, data: new Uint8Array(), size: 0, at: Date.now() }]]);
  const open = new Map<number, { node: Node; pos: number; append: boolean }>();
  let nextFd = 10;

  const get = (path: string) => {
    const node = nodes.get(clean(path));
    if (!node) throw fail("ENOENT");
    return node;
  };
  const file = (fd: number) => {
    const f = open.get(fd);
    if (!f) throw fail("EBADF");
    return f;
  };
  const add = (path: string, mode: number) => {
    if (!((nodes.get(parent(clean(path)))?.mode ?? 0) & DIR)) throw fail("ENOENT");
    const node = { mode, data: new Uint8Array(), size: 0, at: Date.now() };
    nodes.set(clean(path), node);
    return node;
  };
  const resize = (node: Node, size: number) => {
    if (size > node.data.length) {
      const data = new Uint8Array(Math.max(size, node.data.length * 2));
      data.set(node.data.subarray(0, node.size));
      node.data = data;
    } else if (size < node.size) node.data.fill(0, size, node.size);
    node.size = size;
  };
  const stat = (node: Node) => ({
    dev: 0, ino: 0, mode: node.mode, nlink: 1, uid: 0, gid: 0, rdev: 0, size: node.size, blksize: 4096, blocks: 0,
    atimeMs: node.at, mtimeMs: node.at, ctimeMs: node.at, isDirectory: () => !!(node.mode & DIR),
  });
  const children = (path: string) => [...nodes.keys()].filter((p) => p !== "/" && parent(p) === clean(path));
  const remove = (path: string) => {
    get(path);
    if (children(path).length) throw fail("ENOTEMPTY");
    nodes.delete(clean(path));
  };

  const calls = {
    open: (path: string, flags: number, mode: number) => {
      const there = nodes.get(clean(path));
      if (there && flags & constants.O_CREAT && flags & constants.O_EXCL) throw fail("EEXIST");
      const node = there ?? (flags & constants.O_CREAT ? add(path, FILE | mode) : get(path));
      if (flags & constants.O_TRUNC) resize(node, 0);
      open.set(nextFd, { node, pos: 0, append: !!(flags & constants.O_APPEND) });
      return nextFd++;
    },
    close: (fd: number) => void (file(fd), open.delete(fd)),
    read: (fd: number, buf: Uint8Array, offset: number, length: number, position: number | null) => {
      const f = file(fd);
      const from = position ?? f.pos;
      const part = f.node.data.subarray(from, Math.min(from + length, f.node.size));
      buf.set(part, offset);
      if (position === null) f.pos += part.length;
      return part.length;
    },
    write: (fd: number, buf: Uint8Array, offset: number, length: number, position: number | null) => {
      const part = buf.subarray(offset, offset + length);
      if (fd <= 2) {
        console.error(new TextDecoder().decode(part));
        return length;
      }
      const f = file(fd);
      const from = position ?? (f.append ? f.node.size : f.pos);
      if (from + length > f.node.size) resize(f.node, from + length);
      f.node.data.set(part, from);
      f.node.at = Date.now();
      if (position === null) f.pos = from + length;
      return length;
    },
    stat: (path: string) => stat(get(path)),
    lstat: (path: string) => stat(get(path)),
    fstat: (fd: number) => stat(file(fd).node),
    mkdir: (path: string, mode: number) => {
      if (nodes.has(clean(path))) throw fail("EEXIST");
      add(path, DIR | mode);
    },
    readdir: (path: string) => (get(path), children(path).map((p) => p.slice(p.lastIndexOf("/") + 1))),
    unlink: remove,
    rmdir: remove,
    rename: (from: string, to: string) => {
      const node = get(from);
      const [a, b] = [clean(from), clean(to)];
      for (const [p, n] of [...nodes]) {
        if (!p.startsWith(`${a}/`)) continue;
        nodes.delete(p);
        nodes.set(b + p.slice(a.length), n);
      }
      nodes.delete(a);
      nodes.set(b, node);
    },
    truncate: (path: string, size: number) => resize(get(path), size),
    ftruncate: (fd: number, size: number) => resize(file(fd).node, size),
    fsync: () => {},
    chmod: () => {},
    fchmod: () => {},
    utimes: () => {},
  };
  const withCallback =
    (call: (...args: never[]) => unknown) =>
    (...args: unknown[]) => {
      const done = args.pop() as Done;
      let value: unknown;
      try {
        value = call(...(args as never[]));
      } catch (err) {
        return done(err as Error);
      }
      done(null, value);
    };
  return { constants, ...Object.fromEntries(Object.entries(calls).map(([name, call]) => [name, withCallback(call)])) };
}
