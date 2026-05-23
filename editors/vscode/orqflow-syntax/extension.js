const fs = require("fs");
const path = require("path");
const childProcess = require("child_process");
const vscode = require("vscode");

let client;

function activate(context) {
  client = new OrqLspClient(context);
  context.subscriptions.push(client);
}

function deactivate() {
  client?.dispose();
}

class OrqLspClient {
  constructor(context) {
    this.context = context;
    this.sequence = 1;
    this.pending = new Map();
    this.buffer = Buffer.alloc(0);
    this.openDocuments = new Set();
    this.output = vscode.window.createOutputChannel("OrqFlow LSP");
    this.diagnostics = vscode.languages.createDiagnosticCollection("orqlsp");
    this.context.subscriptions.push(this.output);
    this.context.subscriptions.push(this.diagnostics);

    this.startServer();
    this.context.subscriptions.push(vscode.workspace.onDidOpenTextDocument((document) => this.didOpen(document)));
    this.context.subscriptions.push(vscode.workspace.onDidChangeTextDocument((event) => this.didChange(event.document)));
    this.context.subscriptions.push(vscode.workspace.onDidSaveTextDocument((document) => this.didSave(document)));
    this.context.subscriptions.push(
      vscode.languages.registerDefinitionProvider({ language: "orq" }, {
        provideDefinition: (document, position) => this.provideDefinition(document, position),
      }),
    );
    this.context.subscriptions.push(
      vscode.languages.registerReferenceProvider({ language: "orq" }, {
        provideReferences: (document, position) => this.provideReferences(document, position),
      }),
    );

    for (const document of vscode.workspace.textDocuments) {
      this.didOpen(document);
    }
  }

  startServer() {
    const command = resolveServerCommand();
    this.output.appendLine(`Starting orqlsp: ${command}`);
    this.process = childProcess.spawn(command, [], { stdio: ["pipe", "pipe", "pipe"] });
    this.process.stdout.on("data", (chunk) => this.read(chunk));
    this.process.stderr.on("data", (chunk) => this.output.append(`[orqlsp] ${chunk}`));
    this.process.on("error", (error) => {
      this.output.appendLine(`Failed to start orqlsp: ${error.message}`);
      vscode.window.showErrorMessage(`Failed to start orqlsp: ${error.message}`);
      this.process = undefined;
    });
    this.process.on("exit", () => {
      this.output.appendLine("orqlsp exited");
      this.process = undefined;
    });
    this.request("initialize", {
      processId: process.pid,
      rootUri: vscode.workspace.workspaceFolders?.[0]?.uri.toString() ?? null,
      capabilities: {},
    });
    this.notify("initialized", {});
  }

  didOpen(document) {
    if (!isOrqDocument(document) || !this.process) {
      return;
    }
    this.openDocuments.add(document.uri.toString());
    this.notify("textDocument/didOpen", {
      textDocument: {
        uri: document.uri.toString(),
        languageId: "orq",
        version: document.version,
        text: document.getText(),
      },
    });
  }

  didChange(document) {
    if (!isOrqDocument(document) || !this.process) {
      return;
    }
    if (!this.openDocuments.has(document.uri.toString())) {
      this.didOpen(document);
      return;
    }
    this.notify("textDocument/didChange", {
      textDocument: { uri: document.uri.toString(), version: document.version },
      contentChanges: [{ text: document.getText() }],
    });
  }

  didSave(document) {
    if (!isOrqDocument(document) || !this.process) {
      return;
    }
    this.notify("textDocument/didSave", {
      textDocument: { uri: document.uri.toString() },
      text: document.getText(),
    });
  }

  read(chunk) {
    this.buffer = Buffer.concat([this.buffer, chunk]);
    while (true) {
      const headerEnd = this.buffer.indexOf("\r\n\r\n");
      if (headerEnd === -1) {
        return;
      }
      const header = this.buffer.subarray(0, headerEnd).toString("utf8");
      const lengthMatch = header.match(/Content-Length: (\d+)/i);
      if (!lengthMatch) {
        this.buffer = this.buffer.subarray(headerEnd + 4);
        continue;
      }
      const length = Number(lengthMatch[1]);
      const messageStart = headerEnd + 4;
      const messageEnd = messageStart + length;
      if (this.buffer.length < messageEnd) {
        return;
      }
      const payload = this.buffer.subarray(messageStart, messageEnd).toString("utf8");
      this.buffer = this.buffer.subarray(messageEnd);
      try {
        this.handleMessage(JSON.parse(payload));
      } catch (error) {
        this.output.appendLine(`Failed to read orqlsp message: ${error.message}`);
      }
    }
  }

  handleMessage(message) {
    if (message.id !== undefined && this.pending.has(message.id)) {
      const pending = this.pending.get(message.id);
      this.pending.delete(message.id);
      pending.resolve(message.result);
      return;
    }
    if (message.method !== "textDocument/publishDiagnostics") {
      return;
    }
    const uri = vscode.Uri.parse(message.params.uri);
    const diagnostics = message.params.diagnostics.map((diagnostic) => {
      const item = new vscode.Diagnostic(
        new vscode.Range(
        diagnostic.range.start.line,
        diagnostic.range.start.character,
        diagnostic.range.end.line,
        diagnostic.range.end.character,
        ),
        diagnostic.message,
        diagnostic.severity === 1 ? vscode.DiagnosticSeverity.Error : vscode.DiagnosticSeverity.Warning,
      );
      item.source = diagnostic.source ?? "orqlsp";
      return item;
    });
    this.output.appendLine(`Published ${diagnostics.length} diagnostics for ${uri.fsPath}`);
    this.diagnostics.set(uri, diagnostics);
  }

  async provideDefinition(document, position) {
    if (!isOrqDocument(document) || !this.process) {
      return undefined;
    }
    if (!this.openDocuments.has(document.uri.toString())) {
      this.didOpen(document);
    }
    const result = await this.request("textDocument/definition", {
      textDocument: { uri: document.uri.toString() },
      position: { line: position.line, character: position.character },
    });
    if (!result) {
      return undefined;
    }
    if (Array.isArray(result)) {
      return result.map((location) => toVSCodeLocation(location));
    }
    return toVSCodeLocation(result);
  }

  async provideReferences(document, position) {
    if (!isOrqDocument(document) || !this.process) {
      return undefined;
    }
    if (!this.openDocuments.has(document.uri.toString())) {
      this.didOpen(document);
    }
    const result = await this.request("textDocument/references", {
      textDocument: { uri: document.uri.toString() },
      position: { line: position.line, character: position.character },
      context: { includeDeclaration: true },
    });
    if (!Array.isArray(result)) {
      return undefined;
    }
    return result.map((location) => toVSCodeLocation(location));
  }

  request(method, params) {
    const id = this.sequence++;
    const pending = new Promise((resolve) => {
      const timeout = setTimeout(() => {
        this.pending.delete(id);
        resolve(undefined);
      }, 2000);
      this.pending.set(id, {
        resolve: (value) => {
          clearTimeout(timeout);
          resolve(value);
        },
      });
    });
    this.send({ jsonrpc: "2.0", id, method, params });
    return pending;
  }

  notify(method, params) {
    this.send({ jsonrpc: "2.0", method, params });
  }

  send(message) {
    if (!this.process) {
      return;
    }
    const payload = JSON.stringify(message);
    this.process.stdin.write(`Content-Length: ${Buffer.byteLength(payload, "utf8")}\r\n\r\n${payload}`);
  }

  dispose() {
    this.diagnostics.dispose();
    if (this.process) {
      this.request("shutdown", null);
      this.notify("exit", null);
      this.process.kill();
    }
  }
}

function toVSCodeLocation(location) {
  return new vscode.Location(
    vscode.Uri.parse(location.uri),
    new vscode.Range(
      location.range.start.line,
      location.range.start.character,
      location.range.end.line,
      location.range.end.character,
    ),
  );
}

function resolveServerCommand() {
  const configuredPath = vscode.workspace.getConfiguration("orqflow").get("lsp.path", "orqlsp");
  const workspaceBin = vscode.workspace.workspaceFolders?.[0]
    ? path.join(vscode.workspace.workspaceFolders[0].uri.fsPath, "bin", process.platform === "win32" ? "orqlsp.exe" : "orqlsp")
    : undefined;
  return workspaceBin && fs.existsSync(workspaceBin) ? workspaceBin : configuredPath;
}

function isOrqDocument(document) {
  return document.languageId === "orq" || document.uri.fsPath.endsWith(".orq");
}

module.exports = { activate, deactivate };
