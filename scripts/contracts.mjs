import Ajv from 'ajv'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'

const json = path => JSON.parse(readFileSync('contracts/v1/' + path))
const ajv = new Ajv({strict: false})
ajv.addSchema(json('schemas/protocol.json'), 'schemas/protocol.json')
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
assert.equal(seen.size, 23)
