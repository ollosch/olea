# Olise

Olise is a tabletop role-playing companion for preparing games and managing play at the table.

## Language

### People and games

**Game**:
A shared tabletop role-playing game that **Players** join, containing **Characters**, their equipment, and **Encounters** using a chosen **System**.

**System**:
The tabletop role-playing ruleset used by a **Game**, such as D&D 5e or AD&D 2e. Each **Game** uses one **System**.
_Also called_: Ruleset

**Player**:
A locally identified participant in Olise, represented by a profile rather than a login account. A **Player** joins a **Game**, may own multiple **Characters**, and may choose or switch their selected **Character** within that **Game**.
_Also called_: Profile

**Game master**:
The **Player** who runs a **Game**, can see everything in it, and assigns and deletes **Characters**.
_Also called_: GM

**Character**:
A player character belonging to one **Game**, optionally owned by a **Player**, with exactly one **Inventory**. A **Player** can select only an owned **Character** from that **Game**, even if marked dead; creatures are not **Characters**.
_Also called_: PC, player character

**Selected character**:
The **Character** a **Player** is currently using in a **Game**. The **Player** sees that **Character**'s personal belongings rather than those of their other **Characters**, and may switch to another eligible **Character**.

### Equipment and currency

**Store**:
A holding place in a **Game** for items and **Currency**, whether carried by a **Character** or kept elsewhere. An **Inventory**, **Stash**, or **Loot** is a kind of **Store**.

**Inventory**:
The **Store** holding what a **Character** carries on their person, with an optionally tracked carrying capacity. Each **Character** automatically has exactly one **Inventory**, visible to the **Player** when it is their **Selected character** and to the **Game master**.
_Avoid_: Carried store

**Stash**:
A **Store** for items and currency kept somewhere by a **Character** or the party rather than carried on a **Character**'s person. A **Character** or the party may have multiple **Stashes**, with optional free-text locations; personal **Stashes** are visible to the **Player** when that is their **Selected character** and to the **Game master**, and party **Stashes** to all **Players** in the **Game**.

**Loot**:
A **Store** of items and currency prepared by the **Game master** for any purpose. It is initially hidden from **Players**, but can be made visible to all **Players** in the **Game**; its optional free-text location is a reminder for the **Game master**.

**Container item**:
An item, such as a backpack or bag, that can hold other items within a **Store**. When moved to another **Store**, it takes its contents with it.

**Transfer**:
The movement of items or currency between **Stores** in the same **Game**. A **Player** transfers in either direction between their **Selected character**'s **Inventory** and an accessible **Stash** or visible **Loot**; the **Game master** may transfer between any **Stores** in the **Game**.

**Currency**:
Money held in a **Store** and treated as part of its belongings, alongside other items.

### Reference and spells

**Catalog**:
The shared reference collection of items, spells, and creatures for Olise's **Systems**.

**Catalog record**:
An item, spell, or creature in the **Catalog**, identified by its **System**, type, source, and source identifier. It is reference material, distinct from a particular item in a **Store** or a live **Combatant**.

**Spellbook**:
A named collection of **Catalog** spells belonging to a **Character**. It is visible to the **Game master** and to the **Player** when that **Character** is their **Selected character**.

### Encounters and combat

**Encounter**:
A reusable preparation group in a **Game**, containing creatures and notes for play. Starting a **Combat** uses that preparation without turning the **Encounter** itself into live combat state.

**Encounter entry**:
A prepared creature or custom entry in an **Encounter**, with a quantity and optional notes. It can represent several creatures rather than one individual participant.

**Combat**:
A live instance of an **Encounter**, with its own **Combatants**, turn order, and round. Changes during play do not change the prepared **Encounter**.

**Combatant**:
An individual participant in a **Combat**, such as a **Character** or a creature, with its own live details such as hit points, initiative, conditions, and notes.
_Also called_: Combat participant

**Turn Tracker**:
The part of Olise used to follow and manage a live **Combat** and its **Combatants**' turns.

**Active combatant**:
The **Combatant** whose turn it is in a **Combat**; changing the order does not itself change whose turn it is.
_Also called_: Active participant
