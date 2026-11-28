/** A family picked from the address book (id) or a typed name (a new card is created on the fly). */
export interface FamilyChoice {
  id: string | null;
  name: string;
}

export const NO_FAMILY: FamilyChoice = { id: null, name: '' };
