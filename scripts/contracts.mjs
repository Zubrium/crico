import Ajv from 'ajv'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'

const json = path => JSON.parse(readFileSync('contracts/v1/' + path))
const ajv = new Ajv({strict: false})
ajv.addSchema(json('schemas/protocol.json'), 'schemas/protocol.json')
const definition = name => ajv.compile({$ref:'schemas/protocol.json#/definitions/'+name})
const envelope = definition('response')
const operation = definition('operation')
const failure = {code:-32001,message:'ACCESS_DENIED',data:{code:'ACCESS_DENIED',category:'authorization',retryable:false,recommendation:'check_permissions'}}
assert(!operation({operation_id:'op',state:'failed'}))
assert(operation({operation_id:'op',state:'failed',failure:'ACCESS_DENIED',failure_details:failure.data}))
assert(!operation({operation_id:'op',state:'succeeded',failure:'ACCESS_DENIED'}))
assert(!operation({operation_id:'op',state:'failed',failure:'ACCESS_DENIED',result:null}))
assert(definition('manifest')({format_version:'1',project_id:'shop',services:[{name:'storage',service_id:'001'}]}))
assert(!definition('manifest')({format_version:1,project_id:'shop',services:[]}))
assert(definition('upload')({size:0,sha256:'0'.repeat(64)}))
assert(!definition('upload')({size:-1,sha256:'wrong'}))
const seen = new Set()
for (const method of json('openrpc.json').methods) {
  assert(!seen.has(method.name))
  seen.add(method.name)
  const name = method.name === 'changes.plan' ? 'plan' : method.name.replaceAll('.', '_')
  const request = json('examples/' + name + '.request.json')
  const response = json('examples/' + name + '.response.json')
  const invalid = json('examples/' + name + '.invalid.json')
  assert.equal(request.method, method.name)
  assert.equal(response.id, request.id)
  assert(definition('request')(request))
  assert(envelope(response))
  assert(!envelope({...response,error:failure}))
  assert(!envelope({...response,id:undefined}))
  assert(envelope({jsonrpc:'2.0',id:request.id,error:failure}))
  assert(!('error' in response))
  const validate = ajv.compile({
    type:'object', additionalProperties:false,
    required:method.params.filter(p=>p.required).map(p=>p.name),
    properties:Object.fromEntries(method.params.map(p=>[p.name,p.schema]))
  })
  assert(validate(request.params), method.name + ': ' + ajv.errorsText(validate.errors))
  assert(!validate(invalid.params), method.name + ': invalid example accepted')
  assert(!validate({...request.params,unknown:true}))
  const check = ajv.compile(method.result.schema)
  assert(check(response.result), method.name + ': ' + ajv.errorsText(check.errors))
}
assert.equal(seen.size, 24)
for (const name of ['resources.validate','changes.preflight','migrations.list']) assert(seen.has(name))
assert(!definition('plan')({change:'unsupported',expected_revision:null}))
assert(definition('plan')({change:'create',expected_revision:null,extra:true}))
