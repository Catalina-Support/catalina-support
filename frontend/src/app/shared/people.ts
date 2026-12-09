/** A person who can be chosen from a local account or an external directory lookup. */
export interface PersonCandidate {
  readonly name: string;
  readonly lastName: string;
  readonly email: string;
  readonly origin: string;
  readonly username?: string;
}
