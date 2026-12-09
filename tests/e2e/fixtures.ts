import { test as base, expect } from '@playwright/test';
import { memberAuth, ownerAuth, readState } from './lib/state';

// Every spec talks to the one seeded server and starts signed in as the owner (use memberAuth for the member).
export const test = base.extend({
  baseURL: async ({}, use) => use(readState().baseURL),
  storageState: ownerAuth,
});
export { expect, memberAuth, ownerAuth, readState };
