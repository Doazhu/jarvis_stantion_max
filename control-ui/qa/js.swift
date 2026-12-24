import Foundation
import JavaScriptCore
let s = try String(contentsOfFile: CommandLine.arguments[1],encoding:.utf8)
let j=JSContext()!
j.exceptionHandler = { _,e in print(e?.toString() ?? "err", e?.forProperty("line")?.toInt32() ?? 0);exit(2) }
j.setObject(s,forKeyedSubscript:"src" as NSString)
j.evaluateScript("new Function(src)")
print("JavaScriptCore syntax OK")
