import * as fs from 'fs';
import * as path from 'path';

export const stateDir = path.join(__dirname, '..', '.state');
export const ownerAuth = path.join(stateDir, 'owner.json');
export const memberAuth = path.join(stateDir, 'member.json');

export const OWNER = { username: 'shubham', password: 'correct-horse-1' };
export const MEMBER = { username: 'priya', password: 'another-pass-123' };

export interface State {
  baseURL: string;
  dataDir: string;
  pid: number;
  profiles: Record<string, string>; // profile name -> id
}

export function readState(): State {
  return JSON.parse(fs.readFileSync(path.join(stateDir, 'state.json'), 'utf8'));
}
