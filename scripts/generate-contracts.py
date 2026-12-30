"""Generate the v1 OpenRPC document, JSON Schema and executable examples."""
import json
from pathlib import Path

root = Path("contracts/v1")
def save(path, value):
    (root / path).write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")

def obj(properties, required=(), extra=True):
    return {"type":"object", "properties":properties, "required":list(required), "additionalProperties":extra}
def array(items):
    return {"type":"array","items":items}
def ref(name):
    return {"$ref":"#/definitions/" + name}
def external(value):
    if isinstance(value, dict):
        return {k: ("schemas/protocol.json" + v if k == "$ref" and v.startswith("#/") else external(v)) for k,v in value.items()}
    if isinstance(value, list):
        return [external(v) for v in value]
    return value
string = {"type":"string"}
nonempty = {"type":"string","minLength":1}
boolean = {"type":"boolean"}
number = {"type":"integer","minimum":0}
nullable = {"type":["string","null"]}
mapping = {"type":"object"}
field = obj({"type":{"enum":["string","bool","number","list","map","object","file"]},"description":string,
             "required":boolean,"sensitive":boolean,"nullable":boolean,"requires_replace":boolean,
             "has_default":boolean,"default":{},"element":ref("field"),"fields":ref("fields")},
            ["type","required"])
fields = {"type":"object","additionalProperties":ref("field")}
resource = obj({"type":nonempty,"description":string,"examples":array(string),"fields":ref("fields"),"outputs":ref("fields"),"preflight":boolean,
                "operations":array(string),"rollback":array(string),"replacement_order":string,"blocks":mapping},["type","fields"])
binding = obj({"project_id":nonempty,"address":nonempty,"resource_key":nonempty,"revision":nonempty,
               "fields":mapping,"prevent_destroy":boolean,"dependencies":array(ref("ref"))},
              ["project_id","address","resource_key","revision","fields"])
operation = obj({"operation_id":nonempty,"project_id":nonempty,"run_id":nonempty,"step_id":nonempty,
                 "state":{"enum":["running","cancel_requested","succeeded","failed","cancelled","unknown"]},
                 "result":{"anyOf":[ref("binding"),{"type":"null"}]},"rollback_ref":string},
                ["operation_id","state"])
details = obj({"code":nonempty,"category":nonempty,"retryable":boolean,"recommendation":nonempty,"context":mapping}, ["code","category","retryable","recommendation"])
operation["properties"].update({"failure":nonempty, "failure_details":ref("error_details"), "phases":array(obj({"phase_id":nonempty,"resource_key":string,"change":nonempty,"state":nonempty}, ["phase_id","change","state"]))})
operation["allOf"]=[
    {"if":{"properties":{"state":{"const":"failed"}}},"then":{"required":["failure"]}},
    {"if":{"properties":{"state":{"const":"succeeded"}}},"then":{"not":{"required":["failure"]}},
     "else":{"not":{"required":["result"]}}}
]
definitions = {
    "error_details":details,
    "request":obj({"jsonrpc":{"const":"2.0"},"id":nonempty,"method":nonempty,"params":mapping},["jsonrpc","id","method","params"],False),
    "response":{**obj({"jsonrpc":{"const":"2.0"},"id":nonempty,"result":mapping,"error":ref("error")},["jsonrpc","id"]),
                "oneOf":[{"required":["result"]},{"required":["error"]}]},
    "upload":obj({"sha256":{"type":"string","pattern":"^[a-f0-9]{64}$"},"size":number},["sha256","size"],False),
    "manifest":obj({"format_version":{"const":"1"},"project_id":nonempty,"services":array(obj({"name":nonempty,"service_id":nonempty},["name","service_id"],False))},["format_version","project_id","services"],False),
    "report":obj({"version":{"const":"1"},"status":nonempty,"result":mapping,"error_details":ref("error_details")},["version","status","result"]),
    "journal":obj({"version":{"const":"1"},"run_id":nonempty,"plan":mapping,"states":array(nonempty),"wave":number},["version","run_id","plan","states","wave"]),

    "field":field, "fields":fields, "resource":resource, "binding":binding, "operation":operation,
    "ref":obj({"service_id":nonempty,"resource_key":nonempty},["service_id","resource_key"]),
    "error":obj({"code":{"type":"integer"},"message":string,
                 "data":obj({"code":nonempty,"category":string,"retryable":boolean,"recommendation":string,"context":mapping},["code","category","retryable","recommendation"])},["code","message","data"]),
    "discovery":obj({"api_version":{"const":"1"},"service_id":nonempty,"schema_version":nonempty,
        "max_parallelism":{"type":"integer","minimum":1},"atomic_group_size":number,"atomic_types":array(string),
        "batch_group_size":number,"batch_types":array(string),"event_types":array(obj({"type":nonempty,"version":nonempty,"fields":ref("fields")},["type","version","fields"])),
        "resources":{"type":"object","additionalProperties":ref("resource")},
        "actions":{"type":"object","additionalProperties":ref("resource")},
        "data_sources":{"type":"object","additionalProperties":ref("resource")},
        "functions":mapping,"capabilities":obj({"plan":boolean,"apply":boolean},["plan","apply"])},
        ["api_version","service_id","schema_version","max_parallelism","resources","capabilities"]),
    "plan":obj({"change":{"enum":["create","noop","update","delete","move","replace","action","binding_update","adopt"]},
        "expected_revision":nullable,"resource_key":string,"diff":mapping,"outputs":mapping,
        "secret_bindings":array(string),"effective_fields":mapping,"replacement_order":string},
        ["change","expected_revision"]),
    "page":obj({"items":array(ref("binding")),"next_cursor":nullable},["items","next_cursor"]),
}
common = {"api_version":{"const":"1"},"service_id":nonempty,"schema_version":nonempty,"project_id":nonempty}
all_params = {**common, **{k:string for k in ("address","run_id","step_id","idempotency_key","resource_key","revision",
    "expected_revision","change","operation_id","subscriber_id","event_id","recipient_service_id","from","name","type",
    "source_run_id","source_operation_id","rollback_ref","from_version","to_version","cursor","group_id")}, "inputs":mapping,"arguments":mapping,"args":array({}),
    "items":array(mapping),"secret_bindings":mapping,"dependencies":array(ref("ref")),"prevent_destroy":boolean,"protect_set":boolean,"generation":number,
    "ignore_changes":array(string),"desired":obj({"kind":nonempty,"fields":mapping,"from":string},["kind"],False)}
# Values explicitly nullable on apply and status.
for k in ("revision","expected_revision"): all_params[k] = nullable
base = {"api_version":"1","service_id":"storage-01","schema_version":"1","project_id":"shop"}
plan_sample = {**base,"address":"bucket.assets","desired":{"kind":"resource","fields":{"name":"shop-assets"}}}
apply_sample = {**base,"address":"bucket.assets","run_id":"run","step_id":"0","idempotency_key":"run:0:0",
                "change":"create","inputs":{"name":"shop-assets"}}
op = {"operation_id":"op","state":"running"}
binding_sample = {"project_id":"shop","address":"bucket.assets","resource_key":"key","revision":"1","fields":{"name":"shop-assets"}}
# name, required parameters, request example, result schema, response example
methods = [
 ("discovery",["api_versions"],{"api_versions":["1"]},ref("discovery"),
  {"api_version":"1","service_id":"storage-01","schema_version":"1","max_parallelism":1,
   "resources":{"bucket":{"type":"bucket","fields":{"name":{"type":"string","required":True}}}},
   "capabilities":{"plan":True,"apply":False}}),
 ("changes.plan",["address","desired"],plan_sample,ref("plan"),{"change":"create","expected_revision":None,"resource_key":"","diff":{},"outputs":{},"secret_bindings":[]}),
 ("changes.apply",["address","run_id","step_id","idempotency_key","change"],apply_sample,ref("operation"),op),
 ("changes.apply_group",["run_id","group_id","items"],{**base,"run_id":"run","group_id":"group","items":[apply_sample,{**apply_sample,"address":"bucket.other","step_id":"1","idempotency_key":"run:0:1"}]},obj({"operations":array(ref("operation"))},["operations"]),{"operations":[op]}),
 ("changes.apply_batch",["run_id","group_id","items"],{**base,"run_id":"run","group_id":"batch","items":[apply_sample,{**apply_sample,"address":"bucket.other","step_id":"1","idempotency_key":"run:0:1"}]},obj({"operations":array(ref("operation"))},["operations"]),{"operations":[op]}),
 ("changes.prepare",["address","run_id","step_id","idempotency_key","inputs"],apply_sample,obj({"tickets":mapping},["tickets"]),{"tickets":{"payload":"/files/ticket.signature"}}),
 ("changes.preflight",["address","change"],{**base,"address":"bucket.assets","change":"create","inputs":{"name":"assets"}},obj({"state":{"enum":["passed","failed","unchecked"]},"reason":string},["state"]),{"state":"passed"}),
 ("resources.validate",["address","type","inputs"],{**base,"address":"bucket.assets","type":"bucket","inputs":{"name":"assets"},"unknown_paths":[]},obj({"valid":boolean,"diagnostics":array({}),"deferred_rules":array(string)},["valid","diagnostics","deferred_rules"]),{"valid":True,"diagnostics":[],"deferred_rules":[]}),
 ("resources.list",[],base,ref("page"),{"items":[],"next_cursor":None}),
 ("resources.read",["resource_key"],{**base,"resource_key":"key"},mapping,{"exists":False}),
 ("resources.drift",["resource_key"],{**base,"resource_key":"key"},mapping,{"state":"unchanged","changed_paths":[]}),
 ("resources.adopt",["address","resource_key","revision","run_id","step_id","idempotency_key"],{**apply_sample,"resource_key":"key","revision":"1","change":"adopt"},ref("operation"),op),
 ("resources.export",["address","resource_key"],{**base,"address":"bucket.assets","resource_key":"key"},obj({"fields":mapping},["fields"]),{"fields":{"name":"assets"}}),
 ("operations.status",[],{**base,"operation_id":"op"},ref("operation"),op),
 ("operations.list",["run_id"],{**base,"run_id":"run"},obj({"items":array(ref("operation")),"next_cursor":nullable,"complete":boolean},["items","complete"]),{"items":[],"next_cursor":None,"complete":True}),
 ("operations.cancel",["operation_id"],{**base,"operation_id":"op"},ref("operation"),op),
 ("outputs.read",["resource_key","name"],{**base,"resource_key":"key","name":"url"},obj({"value":{},"type":string,"sensitive":boolean},["value","type","sensitive"]),{"value":"https://example.test","type":"string","sensitive":False}),
 ("functions.call",["name","args"],{**base,"name":"normalize","args":["X"]},obj({"value":{},"type":string},["value","type"]),{"value":"x","type":"string"}),
 ("data.read",["address","type","arguments"],{**base,"address":"data.region.current","type":"region","arguments":{"name":"west"}},obj({"values":mapping,"sensitive_paths":array(string),"revision":string},["values","sensitive_paths","revision"]),{"values":{"id":"west"},"sensitive_paths":[],"revision":"1"}),
 ("rollback.plan",["address","source_run_id","source_operation_id","rollback_ref"],{**base,"address":"bucket.assets","source_run_id":"run","source_operation_id":"op","rollback_ref":"ref"},obj({"available":boolean,"change":{"enum":["rollback","completed"]},"expected_revision":nullable,"resource_key":string},["available","change"]),{"available":True,"change":"rollback","expected_revision":"1","resource_key":"key"}),
 ("secrets.bind",["address","inputs"],{**base,"address":"account.web","inputs":{"password":"example"}},obj({"bindings":mapping},["bindings"]),{"bindings":{"password":"opaque-binding"}}),
 ("migrations.list",["from_version","to_version"],{**base,"from_version":"1","to_version":"2"},obj({"migrations":array(obj({"id":nonempty,"from_version":nonempty,"to_version":nonempty,"renames":mapping},["id","from_version","to_version","renames"]))},["migrations"]),{"migrations":[{"id":"rename","from_version":"1","to_version":"2","renames":{"bucket":{"old_name":"name"}}}]}),
 ("events.dead_letters",[],base,obj({"items":array(mapping),"next_cursor":nullable},["items","next_cursor"]),{"items":[],"next_cursor":None}),
 ("events.redrive",["subscriber_id","event_id","generation"],{**base,"subscriber_id":"audit","event_id":"event","generation":1},mapping,{"state":"pending"}),
]
rpc = []
for name, required, sample, result, response in methods:
    req = list(required) if name == "discovery" else list(common) + list(required)
    properties = {"api_versions":array(nonempty)} if name == "discovery" else all_params
    if name == "resources.validate":
        properties = {**common, "address":nonempty, "type":nonempty, "inputs":mapping, "unknown_paths":array(nonempty)}
    req_schema = obj(properties, req, False)
    definitions["request_" + name.replace(".","_")] = req_schema
    definitions["result_" + name.replace(".","_")] = result
    rpc.append({"name":name,"paramStructure":"by-name",
        "params":[{"name":k,"required":k in req,"schema":external(v)} for k,v in properties.items()],
        "result":{"name":"result","schema":{"$ref":"schemas/protocol.json#/definitions/result_" + name.replace(".","_")}}})
    stem = "plan" if name == "changes.plan" else name.replace(".","_")
    save("examples/" + stem + ".request.json",{"jsonrpc":"2.0","id":"1","method":name,"params":sample})
    save("examples/" + stem + ".response.json",{"jsonrpc":"2.0","id":"1","result":response})
    bad = dict(sample)
    if req: bad.pop(req[-1],None)
    save("examples/" + stem + ".invalid.json",{"jsonrpc":"2.0","id":"1","method":name,"params":bad})
save("schemas/protocol.json",{"$schema":"http://json-schema.org/draft-07/schema#","definitions":definitions})
save("openrpc.json",{"openrpc":"1.3.2","info":{"title":"Crico RPC v1","version":"1.0.0"},"methods":rpc})
