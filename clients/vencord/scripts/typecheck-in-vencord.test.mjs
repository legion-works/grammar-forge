import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { afterAll, beforeAll, expect, test } from 'vitest'

const script = resolve('scripts/typecheck-in-vencord.sh')
let directory
let checkout
let otherCheckout
let bin

function git(directory, ...args) {
    const result = spawnSync('git', ['-C', directory, ...args], { encoding: 'utf8' })
    expect(result.status, result.stderr).toBe(0)
}

function makeCheckout(folder, { name = 'vencord', hasTestScript = true, commitTsconfig = true } = {}) {
    const path = join(directory, folder)
    mkdirSync(path)
    const scripts = hasTestScript ? { 'test:ts': 'tsc --noEmit' } : {}
    writeFileSync(join(path, 'package.json'), JSON.stringify({ name, scripts }))
    writeFileSync(join(path, 'tsconfig.json'), '{}')
    git(path, 'init', '--quiet')
    git(path, 'add', 'package.json')
    if (commitTsconfig) git(path, 'add', 'tsconfig.json')
    git(path, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid',
        '-c', 'core.hooksPath=/dev/null', '-c', 'commit.gpgsign=false', 'commit', '--quiet', '-m', 'Fixture')
    return path
}

beforeAll(() => {
    directory = mkdtempSync(join(tmpdir(), 'gf-vencord-refusal-'))
    checkout = makeCheckout('vencord')
    otherCheckout = makeCheckout('other', { name: 'other' })
    bin = join(directory, 'bin')
    mkdirSync(bin)
    writeFileSync(join(bin, 'pnpm'), '#!/bin/sh\nexit 99\n', { mode: 0o700 })
})

afterAll(() => {
    rmSync(directory, { recursive: true, force: true })
})

function expectRefusal(source, temporary, message) {
    const env = { ...process.env, TMPDIR: temporary, PATH: `${bin}:${process.env.PATH}` }
    if (source === undefined) delete env.GF_VENCORD_DIR
    else env.GF_VENCORD_DIR = source
    const result = spawnSync('bash', [script], { cwd: directory, env, encoding: 'utf8' })
    expect(result.status, result.stderr).toBe(2)
    expect(result.stdout).toBe('')
    expect(result.stderr).toContain(message)
}

test('refuses an unset Vencord checkout', () => {
    expectRefusal(undefined, directory, 'Set GF_VENCORD_DIR to a Vencord Git checkout')
})

test('refuses a non-Git directory', () => {
    expectRefusal(directory, directory, 'Set GF_VENCORD_DIR to a Vencord Git checkout')
})

test('refuses a committed repository that is not Vencord', () => {
    expectRefusal(otherCheckout, directory, 'Set GF_VENCORD_DIR to a Vencord Git checkout')
})

test('refuses a Vencord checkout without a test:ts script', () => {
    const source = makeCheckout('no-test-script', { hasTestScript: false })
    expectRefusal(source, directory,
        'Set GF_VENCORD_DIR to a Vencord Git checkout with a committed tsconfig.json and test:ts script.')
})

test('refuses a Vencord checkout with only an untracked tsconfig.json', () => {
    const source = makeCheckout('untracked-tsconfig', { commitTsconfig: false })
    expectRefusal(source, directory,
        'Set GF_VENCORD_DIR to a Vencord Git checkout with a committed tsconfig.json and test:ts script.')
})

test('refuses a missing TMPDIR', () => {
    expectRefusal(checkout, join(directory, 'missing'), 'Set TMPDIR to an existing directory')
})

test('refuses a TMPDIR that is a file', () => {
    expectRefusal(checkout, join(checkout, 'package.json'), 'Set TMPDIR to an existing directory')
})

test('refuses a TMPDIR inside the checkout', () => {
    expectRefusal(checkout, checkout, 'Set TMPDIR to a directory outside the Vencord checkout')
})
