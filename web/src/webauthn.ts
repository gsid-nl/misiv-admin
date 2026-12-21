// Passkeys between the JSON of misiv-admin (go-webauthn) and the browser: the binary fields are
// base64url there, buffers here.

export function fromB64url(s: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (s.length % 4)) % 4)
  const bin = atob((s + pad).replace(/-/g, '+').replace(/_/g, '/'))
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

export function toB64url(b: ArrayBuffer): string {
  let bin = ''
  for (const byte of new Uint8Array(b)) bin += String.fromCharCode(byte)
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

interface Descriptor {
  id: string
  type: PublicKeyCredentialType
  transports?: AuthenticatorTransport[]
}

export interface CreationOptions {
  publicKey: Omit<PublicKeyCredentialCreationOptions, 'challenge' | 'user' | 'excludeCredentials'> & {
    challenge: string
    user: { id: string; name: string; displayName: string }
    excludeCredentials?: Descriptor[]
  }
}

export interface RequestOptions {
  publicKey: Omit<PublicKeyCredentialRequestOptions, 'challenge' | 'allowCredentials'> & {
    challenge: string
    allowCredentials?: Descriptor[]
  }
}

const descriptor = (d: Descriptor): PublicKeyCredentialDescriptor => ({ id: fromB64url(d.id), type: d.type, transports: d.transports })

function needPasskeys() {
  if (!window.isSecureContext) throw new Error('Passkeys need https, or http://localhost: open the page there.')
  if (!navigator.credentials) throw new Error('This browser has no passkeys.')
}

// What the browser says when nothing was chosen or it took too long, in words.
function refused(e: unknown): Error {
  if (e instanceof DOMException) {
    if (e.name === 'NotAllowedError') return new Error('No passkey was chosen, or it took too long.')
    if (e.name === 'InvalidStateError') return new Error('This device has a passkey for this page already.')
    if (e.name === 'SecurityError') return new Error('The passkeys are not for this address: see MISIV_ADMIN_APP_URL.')
  }
  return e instanceof Error ? e : new Error(String(e))
}

// createPasskey makes a passkey and gives what the server checks.
export async function createPasskey(options: CreationOptions): Promise<unknown> {
  needPasskeys()
  const pk = options.publicKey
  let cred: PublicKeyCredential | null
  try {
    cred = (await navigator.credentials.create({
      publicKey: {
        ...pk,
        challenge: fromB64url(pk.challenge),
        user: { ...pk.user, id: fromB64url(pk.user.id) },
        excludeCredentials: (pk.excludeCredentials ?? []).map(descriptor),
      },
    })) as PublicKeyCredential | null
  } catch (e) {
    throw refused(e)
  }
  if (!cred) throw new Error('No passkey was made.')
  const response = cred.response as AuthenticatorAttestationResponse
  return {
    id: cred.id,
    rawId: toB64url(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    response: {
      clientDataJSON: toB64url(response.clientDataJSON),
      attestationObject: toB64url(response.attestationObject),
      transports: response.getTransports?.() ?? [],
    },
    clientExtensionResults: cred.getClientExtensionResults(),
  }
}

// usePasskey asks for a passkey of this page and gives what the server checks.
export async function usePasskey(options: RequestOptions): Promise<unknown> {
  needPasskeys()
  const pk = options.publicKey
  let cred: PublicKeyCredential | null
  try {
    cred = (await navigator.credentials.get({
      publicKey: { ...pk, challenge: fromB64url(pk.challenge), allowCredentials: (pk.allowCredentials ?? []).map(descriptor) },
    })) as PublicKeyCredential | null
  } catch (e) {
    throw refused(e)
  }
  if (!cred) throw new Error('No passkey was chosen.')
  const response = cred.response as AuthenticatorAssertionResponse
  return {
    id: cred.id,
    rawId: toB64url(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? undefined,
    response: {
      clientDataJSON: toB64url(response.clientDataJSON),
      authenticatorData: toB64url(response.authenticatorData),
      signature: toB64url(response.signature),
      userHandle: response.userHandle ? toB64url(response.userHandle) : undefined,
    },
    clientExtensionResults: cred.getClientExtensionResults(),
  }
}
